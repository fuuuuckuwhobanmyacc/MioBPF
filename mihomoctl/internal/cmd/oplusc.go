package cmd

import (
	"os"
	"strings"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/logx"
	"mihomoctl/internal/nest"
	"mihomoctl/internal/oplusgms"
	"mihomoctl/internal/paths"
)

// readOplusGmsEnabled mirrors readAutostart: a missing config/oplus-gms.conf
// means enabled; only an explicit "off" disables the self-heal pass.
func readOplusGmsEnabled(p paths.Paths) (enabled, persisted bool, err error) {
	data, err := os.ReadFile(p.OplusGmsConf())
	if err != nil {
		if os.IsNotExist(err) {
			return true, false, nil
		}
		return true, false, err
	}
	return !strings.EqualFold(strings.TrimSpace(string(data)), "off"), true, nil
}

func oplusGmsStatusPayload(p paths.Paths) map[string]any {
	enabled, persisted, cerr := readOplusGmsEnabled(p)
	out := map[string]any{
		"enabled":   enabled,
		"persisted": persisted,
		"conf":      p.OplusGmsConf(),
	}
	if cerr != nil {
		out["conf_error"] = cerr.Error()
	}
	st := oplusgms.DefaultConfig().Status()
	out["applicable"] = st.Applicable
	out["supported"] = st.Supported
	out["pins"] = st.Pins
	out["maps"] = st.Maps
	out["packages"] = st.Packages
	if st.Note != "" {
		out["note"] = st.Note
	}
	return out
}

// clearOplusGms runs one self-heal pass and records real changes to the
// operation log. Used by the CLI clear command and after core start/restart.
func clearOplusGms(p paths.Paths) (enabled bool, res oplusgms.ClearResult, cerr error) {
	enabled, _, cerr = readOplusGmsEnabled(p)
	if cerr != nil {
		return true, oplusgms.ClearResult{}, cerr
	}
	if !enabled {
		return false, oplusgms.ClearResult{}, nil
	}
	res = oplusgms.DefaultConfig().Clear()
	if res.Applicable && (len(res.Deleted) > 0 || len(res.Failed) > 0) {
		_ = logx.AppendLine(
			p.OperationLog(),
			logx.Event("oplus-gms", "clear deleted=%d failed=%d", len(res.Deleted), len(res.Failed)),
			logx.DefaultMaxBytes,
			logx.DefaultKeep,
		)
	}
	return true, res, nil
}

// oplusGmsClearOnStart is called after a successful core start/restart. It is
// best-effort: errors never fail the start, and non-Oplus devices return nil
// without adding anything to the start response.
func oplusGmsClearOnStart(p paths.Paths) map[string]any {
	enabled, res, err := clearOplusGms(p)
	if err != nil || !enabled || !res.Applicable {
		return nil
	}
	out := map[string]any{
		"applicable":   true,
		"deleted":      len(res.Deleted),
		"maps_checked": res.MapsChecked,
	}
	if len(res.Failed) > 0 {
		out["failed"] = len(res.Failed)
	}
	if res.Note != "" {
		out["note"] = res.Note
	}
	return out
}

// oplusGmsPins is the os.Stat-only gate for hot paths (status/probe).
func oplusGmsPins() []string {
	return oplusgms.PinPaths(oplusgms.DefaultMapPaths)
}

func cmdOplusGms(args []string) (any, error) {
	if len(args) == 0 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl oplus-gms status | oplus-gms clear"))
	}
	p := paths.Load()
	switch args[0] {
	case "status":
		if _, err := nest.Parse(args[1:], "quiet"); err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "oplus-gms status"))
		}
		return obj(map[string]any{"oplus_gms": oplusGmsStatusPayload(p)}), nil
	case "clear":
		if _, err := nest.Parse(args[1:], "quiet"); err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "oplus-gms clear"))
		}
		enabled, res, cerr := clearOplusGms(p)
		if cerr != nil {
			return fail(errs.Wrap(errs.CodeInternal, cerr, "read config/oplus-gms.conf"))
		}
		out := map[string]any{"enabled": enabled}
		if !enabled {
			out["applicable"] = false
			out["skipped"] = "disabled by config/oplus-gms.conf"
			out["deleted"] = []oplusgms.DeletedEntry{}
			out["deleted_count"] = 0
			return obj(out), nil
		}
		out["applicable"] = res.Applicable
		out["supported"] = res.Supported
		out["maps_checked"] = res.MapsChecked
		out["deleted"] = res.Deleted
		out["deleted_count"] = len(res.Deleted)
		if len(res.Failed) > 0 {
			out["failed"] = res.Failed
		}
		if res.Note != "" {
			out["note"] = res.Note
		}
		return obj(out), nil
	default:
		return fail(errs.New(errs.CodeUsage, "unknown oplus-gms subcommand %q", args[0]))
	}
}

package cmd

import (
	"os"
	"strings"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/nest"
	"mihomoctl/internal/paths"
)

// readAutostart reports the persisted boot behavior. A missing file (or any
// value other than "on") means the core is not started at boot; only an
// explicit "on" enables autostart.
func readAutostart(p paths.Paths) (enabled, persisted bool, err error) {
	data, err := os.ReadFile(p.AutostartFile())
	if err != nil {
		if os.IsNotExist(err) {
			return false, false, nil
		}
		return false, false, err
	}
	return strings.EqualFold(strings.TrimSpace(string(data)), "on"), true, nil
}

func autostartInfo(p paths.Paths) map[string]any {
	enabled, persisted, err := readAutostart(p)
	info := map[string]any{
		"enabled":   enabled,
		"path":      p.AutostartFile(),
		"persisted": persisted,
	}
	if err != nil {
		info["warning"] = err.Error()
	}
	return info
}

func cmdAutostart(args []string) (any, error) {
	a, err := nest.Parse(args, "quiet")
	if err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "autostart"))
	}
	if len(a.Pos) > 1 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl autostart [on|off]"))
	}
	p := paths.Load()
	if len(a.Pos) == 0 {
		return obj(autostartInfo(p)), nil
	}
	want := strings.ToLower(strings.TrimSpace(a.Pos[0]))
	if want != "on" && want != "off" {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl autostart [on|off]"))
	}
	res, err := withLock(p, func() (any, error) {
		before, _, _ := readAutostart(p)
		if err := fsx.AtomicWriteFile(p.AutostartFile(), []byte(want+"\n"), 0o600); err != nil {
			return nil, errs.Wrap(errs.CodeInternal, err, "write autostart.conf")
		}
		info := autostartInfo(p)
		info["changed"] = before != (want == "on")
		return obj(info), nil
	})
	return res, err
}

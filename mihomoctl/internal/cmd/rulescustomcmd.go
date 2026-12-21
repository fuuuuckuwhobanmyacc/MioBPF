package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"time"

	"mihomoctl/internal/configx"
	"mihomoctl/internal/customrules"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/nest"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/txn"
)

type customRulesApplySpec struct {
	Schema int                `json:"schema"`
	Rules  []customrules.Rule `json:"rules"`
}

// cmdRulesCustom implements the controller-facing custom rule editor:
//
//	rules custom list
//	rules custom apply --stdin
//
// apply replaces the whole config/custom-rules.json atomically (same shape as
// apps apply): validate -> lock -> snapshot -> write -> merge + mihomo -t ->
// commit -> hot reload (core running) or disk only (core stopped). Any failure
// rolls the snapshot back.
func cmdRulesCustom(p paths.Paths, args []string, stdin io.Reader) (any, error) {
	if len(args) == 0 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl rules custom list | rules custom apply --stdin"))
	}
	switch args[0] {
	case "list":
		a, err := nest.Parse(args[1:], "quiet")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "rules custom list"))
		}
		if len(a.Pos) != 0 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl rules custom list"))
		}
		cf, lerr := customrules.Load(p)
		if lerr != nil {
			return nil, lerr
		}
		enabled := 0
		for _, r := range cf.Rules {
			if r.Enabled {
				enabled++
			}
		}
		return obj(map[string]any{
			"path":          p.CustomRulesFile(),
			"schema":        cf.Schema,
			"rules":         cf.Rules,
			"count":         len(cf.Rules),
			"enabled_count": enabled,
			"revision":      policyRevision(p.CustomRulesFile()),
		}), nil
	case "apply":
		a, err := nest.Parse(args[1:], "stdin")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "rules custom apply"))
		}
		if len(a.Pos) != 0 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl rules custom apply --stdin"))
		}
		if !a.Has("stdin") || stdin == nil {
			return fail(errs.New(errs.CodeUsage, "rules custom apply requires --stdin input"))
		}
		data, rerr := io.ReadAll(io.LimitReader(stdin, 256<<10))
		if rerr != nil {
			return fail(errs.Wrap(errs.CodeUsage, rerr, "read rules custom apply stdin"))
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		var spec customRulesApplySpec
		if derr := dec.Decode(&spec); derr != nil {
			return fail(errs.New(errs.CodeUsage, "invalid rules custom apply JSON: %v", derr))
		}
		var trailing any
		if derr := dec.Decode(&trailing); derr != io.EOF {
			return fail(errs.New(errs.CodeUsage, "rules custom apply JSON has trailing data"))
		}
		if spec.Schema != customrules.SchemaVersion {
			return fail(errs.New(errs.CodeUsage, "rules custom apply schema must be %d", customrules.SchemaVersion))
		}
		normalized, nerr := customrules.Normalize(spec.Rules)
		if nerr != nil {
			return fail(nerr)
		}
		return withLock(p, func() (any, error) {
			return applyCustomRules(p, normalized)
		})
	default:
		return fail(errs.New(errs.CodeUsage, "unknown rules custom subcommand %q", args[0]))
	}
}

func applyCustomRules(p paths.Paths, rules []customrules.Rule) (any, error) {
	path := p.CustomRulesFile()
	snap := txn.Capture(path, p.RuntimeConfig(), p.RuntimeConfigBak(), p.NodesIndex(), p.RevisionsFile())
	if err := customrules.Save(p, &customrules.File{Schema: customrules.SchemaVersion, Rules: rules}); err != nil {
		_ = snap.Restore()
		return nil, err
	}
	b, berr := configx.Build(p)
	if berr != nil {
		_ = snap.Restore()
		return nil, berr
	}
	if cerr := configx.Commit(p, b); cerr != nil {
		_ = snap.Restore()
		return nil, cerr
	}
	running, _ := proc.IsRunning(p)
	hotReloaded := false
	if running {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		herr := proc.Client(p).ReloadConfig(ctx, p.RuntimeConfig(), false)
		cancel()
		if herr != nil {
			_ = snap.Restore()
			return nil, errs.New("reload_failed", "hot reload failed, custom rules change rolled back: %s", redact.String(herr.Error()))
		}
		hotReloaded = true
	}
	enabled := 0
	for _, r := range rules {
		if r.Enabled {
			enabled++
		}
	}
	revision := ""
	if data, err := os.ReadFile(path); err == nil {
		revision = fsx.SHA256Bytes(data)
	}
	return obj(map[string]any{
		"applied":        true,
		"rules":          rules,
		"count":          len(rules),
		"enabled_count":  enabled,
		"validated":      true,
		"hot_reloaded":   hotReloaded,
		"running":        running,
		"runtime_sha256": b.SHA256,
		"revision":       revision,
		"warnings":       b.Warnings,
	}), nil
}

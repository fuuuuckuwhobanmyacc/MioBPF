package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"time"

	"mihomoctl/internal/configx"
	"mihomoctl/internal/customgroups"
	"mihomoctl/internal/customrules"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/nest"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/submeta"
	"mihomoctl/internal/txn"
)

type customGroupsApplySpec struct {
	Schema int                  `json:"schema"`
	Groups []customgroups.Group `json:"groups"`
	// Optional one-stop editor payload: rules for ReplaceActions are
	// replaced by Rules atomically with the groups (rename-safe); rules
	// for other actions are read from disk and preserved.
	Rules          *[]customrules.Rule `json:"rules,omitempty"`
	ReplaceActions []string            `json:"replace_actions,omitempty"`
}

// cmdGroups implements the controller-facing custom policy group editor:
//
//	groups list
//	groups apply --stdin
//
// apply replaces config/custom-groups.json atomically, same transaction
// shape as rules custom apply. Deleting or disabling a group that custom
// rules still route into is rejected (NetProxy-style reference protection):
// the user must retarget those rules first.
func cmdGroups(p paths.Paths, args []string, stdin io.Reader) (any, error) {
	if len(args) == 0 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl groups list | groups apply --stdin"))
	}
	switch args[0] {
	case "list":
		a, err := nest.Parse(args[1:], "quiet")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "groups list"))
		}
		if len(a.Pos) != 0 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl groups list"))
		}
		cf, lerr := customgroups.Load(p)
		if lerr != nil {
			return nil, lerr
		}
		return obj(map[string]any{
			"path":     p.CustomGroupsFile(),
			"schema":   cf.Schema,
			"groups":   cf.Groups,
			"count":    len(cf.Groups),
			"revision": policyRevision(p.CustomGroupsFile()),
		}), nil
	case "apply":
		a, err := nest.Parse(args[1:], "stdin")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "groups apply"))
		}
		if len(a.Pos) != 0 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl groups apply --stdin"))
		}
		if !a.Has("stdin") || stdin == nil {
			return fail(errs.New(errs.CodeUsage, "groups apply requires --stdin input"))
		}
		data, rerr := io.ReadAll(io.LimitReader(stdin, 256<<10))
		if rerr != nil {
			return fail(errs.Wrap(errs.CodeUsage, rerr, "read groups apply stdin"))
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		var spec customGroupsApplySpec
		if derr := dec.Decode(&spec); derr != nil {
			return fail(errs.New(errs.CodeUsage, "invalid groups apply JSON: %v", derr))
		}
		var trailing any
		if derr := dec.Decode(&trailing); derr != io.EOF {
			return fail(errs.New(errs.CodeUsage, "groups apply JSON has trailing data"))
		}
		if spec.Schema != customgroups.SchemaVersion {
			return fail(errs.New(errs.CodeUsage, "groups apply schema must be %d", customgroups.SchemaVersion))
		}
		return withLock(p, func() (any, error) {
			return applyCustomGroups(p, spec)
		})
	default:
		return fail(errs.New(errs.CodeUsage, "unknown groups subcommand %q", args[0]))
	}
}

func applyCustomGroups(p paths.Paths, spec customGroupsApplySpec) (any, error) {
	raw := spec.Groups
	reserved := map[string]bool{}
	if state, _, err := submeta.Load(p); err == nil && state != nil {
		for _, name := range state.Names() {
			reserved[name] = true
			reserved[configx.SmartGroupName(name)] = true
		}
	}
	groups, nerr := customgroups.Normalize(raw, reserved)
	if nerr != nil {
		return nil, nerr
	}
	// Reference protection: enabled custom rules must not point at a group
	// that this apply deletes or disables.
	enabled := map[string]bool{}
	for _, g := range groups {
		if g.Enabled {
			enabled[g.Name] = true
		}
	}
	// Effective rule set after this apply.
	var mergedRules []customrules.Rule
	replace := map[string]bool{}
	for _, a := range spec.ReplaceActions {
		replace[a] = true
	}
	if rf, err := customrules.Load(p); err == nil {
		for _, r := range rf.Rules {
			if spec.Rules == nil || !replace[r.Action] {
				mergedRules = append(mergedRules, r)
			}
		}
	}
	if spec.Rules != nil {
		mergedRules = append(mergedRules, (*spec.Rules)...)
		normalized, nerr := customrules.Normalize(mergedRules)
		if nerr != nil {
			return nil, nerr
		}
		mergedRules = normalized
	}
	{
		for _, r := range mergedRules {
			if !r.Enabled {
				continue
			}
			switch r.Action {
			case customrules.ActionProxy, customrules.ActionDirect, customrules.ActionReject:
			default:
				if !configx.IsBusinessGroup(r.Action) && !enabled[r.Action] {
					return nil, errs.New(errs.CodeValidate,
						"custom rule %s routes into group %q, which is deleted or disabled; retarget the rule first", r.ID, r.Action)
				}
			}
		}
	}
	path := p.CustomGroupsFile()
	snap := txn.Capture(path, p.CustomRulesFile(), p.RuntimeConfig(), p.RuntimeConfigBak(), p.NodesIndex(), p.RevisionsFile())
	if err := customgroups.Save(p, &customgroups.File{Schema: customgroups.SchemaVersion, Groups: groups}); err != nil {
		_ = snap.Restore()
		return nil, err
	}
	if spec.Rules != nil {
		if err := customrules.Save(p, &customrules.File{Schema: customrules.SchemaVersion, Rules: mergedRules}); err != nil {
			_ = snap.Restore()
			return nil, err
		}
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
			return nil, errs.New("reload_failed", "hot reload failed, custom groups change rolled back: %s", redact.String(herr.Error()))
		}
		hotReloaded = true
	}
	revision := ""
	if data, err := os.ReadFile(path); err == nil {
		revision = fsx.SHA256Bytes(data)
	}
	return obj(map[string]any{
		"applied":        true,
		"groups":         groups,
		"count":          len(groups),
		"validated":      true,
		"hot_reloaded":   hotReloaded,
		"running":        running,
		"runtime_sha256": b.SHA256,
		"revision":       revision,
		"warnings":       b.Warnings,
		"rules":          mergedRules,
	}), nil
}

// isCustomGroup reports whether name is an enabled custom policy group.
func isCustomGroup(p paths.Paths, name string) bool {
	cf, err := customgroups.Load(p)
	if err != nil {
		return false
	}
	return cf.EnabledNames()[name]
}

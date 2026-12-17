package cmd

import (
	"mihomoctl/internal/configx"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/nest"
	"mihomoctl/internal/nodesx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/store"
	"mihomoctl/internal/txn"
	"mihomoctl/internal/yamlutil"
	"os"
)

func cmdNodes(args []string) (any, error) {
	if len(args) == 0 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl nodes list [--group G] | nodes preselect <group> <node>"))
	}
	p := paths.Load()
	switch args[0] {
	case "list":
		a, err := nest.Parse(args[1:], "quiet")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "nodes list"))
		}
		idx, lerr := nodesx.Load(p)
		if lerr != nil {
			return nil, lerr
		}
		filter := a.Get("group", "")
		groups := []nodesx.Group{}
		allowed := map[string]bool{}
		for _, g := range idx.Groups {
			if filter != "" && g.Name != filter {
				continue
			}
			groups = append(groups, g)
			for _, m := range g.Members {
				allowed[m] = true
			}
		}
		if filter != "" && len(groups) == 0 {
			return fail(errs.New(errs.CodeNotFound, "group %q not found in nodes index", filter))
		}
		nodes := map[string]nodesx.Node{}
		for n, nd := range idx.Nodes {
			if filter == "" || allowed[n] {
				nodes[n] = nd
			}
		}
		return obj(map[string]any{
			"index": map[string]any{
				"path":           p.NodesIndex(),
				"generated_at":   idx.GeneratedAt,
				"runtime_sha256": idx.RuntimeSHA256,
				"core_version":   idx.CoreVersion,
				"warnings":       idx.Warnings,
			},
			"groups": groups,
			"nodes":  nodes,
		}), nil
	case "preselect":
		a, err := nest.Parse(args[1:], "quiet")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "nodes preselect"))
		}
		if len(a.Pos) != 2 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl nodes preselect <group> <node>"))
		}
		group, node := a.Pos[0], a.Pos[1]
		res, err := withLock(p, func() (any, error) {
			idx, lerr := nodesx.Load(p)
			if lerr != nil {
				return nil, lerr
			}
			g := idx.Group(group)
			if g == nil {
				return nil, errs.New(errs.CodeNotFound, "group %q not found", group)
			}
			if g.Type != "select" {
				return nil, errs.New(errs.CodeUnsupported, "group %q has type %q; default-selected preselect only applies to type: select groups", group, g.Type)
			}
			found := false
			for _, m := range g.Members {
				if m == node {
					found = true
					break
				}
			}
			if !found {
				return nil, errs.New(errs.CodeNotFound, "node %q is not a member of group %q", node, group)
			}
			path := p.ConfigFragment("proxy-groups.yaml")
			data, rerr := os.ReadFile(path)
			if rerr != nil {
				return nil, errs.Wrap(errs.CodeCorrupt, rerr, "read config/proxy-groups.yaml")
			}
			revs, verr := store.LoadRevisions(p.RevisionsFile())
			if verr != nil {
				return nil, verr
			}
			if cerr := revs.Check("proxy-groups.yaml", fsx.SHA256Bytes(data)); cerr != nil {
				return nil, cerr
			}
			doc, perr := yamlutil.Parse(data)
			if perr != nil {
				return nil, errs.Wrap(errs.CodeCorrupt, perr, "config/proxy-groups.yaml is corrupt")
			}
			root, rterr := yamlutil.Root(doc)
			if rterr != nil {
				return nil, errs.Wrap(errs.CodeCorrupt, rterr, "config/proxy-groups.yaml is corrupt")
			}
			gn := yamlutil.FindGroup(root, group)
			if gn == nil {
				return nil, errs.New(errs.CodeNotFound, "group %q not found in config/proxy-groups.yaml (index may be stale; run merge)", group)
			}
			prev := yamlutil.ScalarValue(yamlutil.MapGet(gn, "default-selected"))
			yamlutil.MapSet(gn, "default-selected", yamlutil.StrNode(node))
			snap := txn.Capture(path, p.RuntimeConfig(), p.RuntimeConfigBak(), p.NodesIndex(), p.RevisionsFile())
			out, merr := yamlutil.Marshal(doc)
			if merr != nil {
				return nil, errs.Wrap(errs.CodeInternal, merr, "marshal proxy-groups.yaml")
			}
			if werr := fsx.AtomicWriteFile(path, out, 0o600); werr != nil {
				return nil, errs.Wrap(errs.CodeInternal, werr, "write proxy-groups.yaml")
			}
			// Only one verified member name changes; skip the slow `mihomo -t`
			// subprocess (about 1.2s on device) for instant switching.
			b, berr := configx.BuildFast(p)
			if berr != nil {
				snap.Restore()
				return nil, berr
			}
			if cerr := configx.Commit(p, b); cerr != nil {
				snap.Restore()
				return nil, cerr
			}
			running, _ := proc.IsRunning(p)
			return obj(map[string]any{
				"group":            group,
				"node":             node,
				"previous_default": prev,
				"runtime_sha256":   b.SHA256,
				"validated":        false,
				"fast_patched":     true,
				"core_started":     false,
				"core_running":     running,
				"note":             "default-selected patched and merged config committed; running core switches via API, next start/reload uses persisted choice",
			}), nil
		})
		return res, err
	default:
		return fail(errs.New(errs.CodeUsage, "unknown nodes subcommand %q", args[0]))
	}
}

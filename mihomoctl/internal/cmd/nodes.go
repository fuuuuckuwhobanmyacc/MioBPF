package cmd

import (
	"os"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/nest"
	"mihomoctl/internal/nodesx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/store"
	"mihomoctl/internal/subx"
	"mihomoctl/internal/txn"
	"mihomoctl/internal/yamlutil"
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
		filter := a.Get("group", "")
		idx, lerr := nodesx.Load(p)
		if lerr != nil {
			// A fresh install has no subscriptions and no nodes cache yet; that is
			// a normal empty state, not an error. Keep filtered queries and the
			// subscribed-but-index-missing case as real errors with distinct codes.
			if code, _, _ := ErrorInfo(lerr); code == errs.CodeNodesIndexMissing && filter == "" {
				subs, serr := subx.List(p)
				if serr != nil {
					return nil, serr
				}
				if len(subs) == 0 {
					return obj(map[string]any{
						"index": map[string]any{
							"path":           p.NodesIndex(),
							"generated_at":   "",
							"runtime_sha256": "",
							"core_version":   "",
							"warnings":       []string{},
						},
						"groups":       []nodesx.Group{},
						"nodes":        map[string]nodesx.Node{},
						"empty_reason": "no_subscriptions",
					}), nil
				}
			}
			return nil, lerr
		}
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
			if typ := yamlutil.ScalarValue(yamlutil.MapGet(gn, "type")); typ != "" && typ != "select" {
				return nil, errs.New(errs.CodeUnsupported, "group %q in config/proxy-groups.yaml is type %q", group, typ)
			}
			prev := yamlutil.ScalarValue(yamlutil.MapGet(gn, "default-selected"))
			if prev == node {
				return obj(map[string]any{
					"group": group, "node": node, "previous_default": prev,
					"changed": false, "fast_patched": true, "runtime_modified": false,
					"core_started": false, "core_running": coreRunning(p),
				}), nil
			}
			snap := txn.Capture(path, p.NodesIndex(), p.RevisionsFile())
			restore := func(cause error) (any, error) {
				_ = snap.Restore()
				return nil, cause
			}
			yamlutil.MapSet(gn, "default-selected", yamlutil.StrNode(node))
			out, merr := yamlutil.Marshal(doc)
			if merr != nil {
				return restore(errs.Wrap(errs.CodeInternal, merr, "marshal proxy-groups.yaml"))
			}
			if werr := fsx.AtomicWriteFile(path, out, 0o600); werr != nil {
				return restore(errs.Wrap(errs.CodeInternal, werr, "write proxy-groups.yaml"))
			}
			// Lightweight UI/index sync only. runtime/config.yaml is deliberately
			// untouched; proc.Start performs the one full Build+validate step.
			for i := range idx.Groups {
				if idx.Groups[i].Name == group {
					idx.Groups[i].DefaultSelected = node
					break
				}
			}
			if serr := nodesx.Save(p, idx); serr != nil {
				return restore(errs.Wrap(errs.CodeInternal, serr, "write cache/nodes-index.json"))
			}
			revs.Set("proxy-groups.yaml", fsx.SHA256Bytes(out))
			if serr := revs.Save(p.RevisionsFile()); serr != nil {
				return restore(errs.Wrap(errs.CodeInternal, serr, "save revisions"))
			}
			return obj(map[string]any{
				"group": group, "node": node, "previous_default": prev,
				"changed": true, "fast_patched": true, "runtime_modified": false,
				"core_started": false, "core_running": coreRunning(p),
				"note": "default-selected patched in proxy-groups.yaml and index only; runtime/config.yaml is rebuilt once on next start",
			}), nil
		})
		return res, err
	default:
		return fail(errs.New(errs.CodeUsage, "unknown nodes subcommand %q", args[0]))
	}
}

func coreRunning(p paths.Paths) bool {
	running, _ := proc.IsRunning(p)
	return running
}

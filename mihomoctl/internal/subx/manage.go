package subx

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	"mihomoctl/internal/configx"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/txn"
	"mihomoctl/internal/yamlutil"
)

type AddOptions struct {
	UpdateMode          string
	AutoUpdate          bool
	UpdateIntervalHours int
	Filter              string
	ExcludeFilter       string
	SourceType          string
	HeadersSet          bool
	Headers             map[string]string
}

// EditOptions uses pointers for optional fields so an explicit empty filter can
// be distinguished from "not supplied".
type EditOptions struct {
	NewName             string
	URL                 *string
	SourceType          *string
	UpdateMode          *string
	AutoUpdate          *bool
	UpdateIntervalHours *int
	Filter              *string
	ExcludeFilter       *string
	HeadersSet          bool
	Headers             map[string]string
}

type OpResult struct {
	Name        string   `json:"name"`
	HotReloaded bool     `json:"hot_reloaded"`
	Restarted   bool     `json:"restarted,omitempty"`
	Warnings    []string `json:"warnings,omitempty"`
}

func withLock(p paths.Paths, fn func() error) error {
	if err := p.EnsureDataDirs(); err != nil {
		return errs.Wrap(errs.CodeInternal, err, "create data dirs")
	}
	lock, err := fsx.AcquireLock(p.LockFile())
	if err != nil {
		return errs.Wrap(errs.CodeInternal, err, "acquire CLI lock")
	}
	defer lock.Release()
	return fn()
}

func reservedSubscriptionName(name string) error {
	upper := strings.ToUpper(strings.TrimSpace(name))
	switch upper {
	case "PROXY", "DIRECT", "REJECT", "REJECT-DROP", "PASS", "GLOBAL", "SMART":
		return errs.New(errs.CodeUsage, "subscription name %q conflicts with a reserved proxy/group name", name)
	}
	if strings.HasPrefix(name, configx.SmartGroupPrefix) {
		return errs.New(errs.CodeUsage, "subscription name must not start with %q", configx.SmartGroupPrefix)
	}
	return nil
}

func snapshotForSubOp(p paths.Paths, names ...string) *txn.Snapshot {
	items := []string{
		p.SubMeta(), p.ConfigFragment("proxy-groups.yaml"),
		p.RuntimeConfig(), p.RuntimeConfigBak(), p.NodesIndex(), p.RevisionsFile(),
	}
	for _, name := range names {
		if name == "" {
			continue
		}
		items = append(items, p.ProviderFile(name), p.HeaderFile(name))
	}
	return txn.Capture(items...)
}

func commitSubscriptionBuild(p paths.Paths, b *configx.BuildResult) error {
	if _, err := configx.PersistProxyDefaultSelected(p, b.DefaultSelected); err != nil {
		return errs.Wrap(errs.CodeInternal, err, "persist PROXY default-selected")
	}
	return configx.Commit(p, b)
}

func reloadAfterStructure(p paths.Paths) (hot bool, restarted bool, err error) {
	running, _ := proc.IsRunning(p)
	if !running {
		return false, false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	herr := proc.Client(p).ReloadConfig(ctx, p.RuntimeConfig(), true)
	if herr == nil {
		return true, false, nil
	}
	if _, serr := proc.Stop(p); serr != nil {
		return false, false, fmt.Errorf("force reload failed: %v; stop for fallback restart failed: %v", herr, serr)
	}
	if _, serr := proc.Start(p, proc.StartOptions{Timeout: 20 * time.Second, SkipMerge: true}); serr != nil {
		return false, false, fmt.Errorf("force reload failed: %v; fallback restart failed: %v", herr, serr)
	}
	return false, true, nil
}

// finishStructure applies a committed structural build to a running core,
// preferring PUT /configs?force=true and falling back to one restart. On
// failure it restores the transaction snapshot and brings the old core back.
func finishStructure(p paths.Paths, snap *txn.Snapshot, name string, b *configx.BuildResult) (*OpResult, error) {
	hot, restarted, rerr := reloadAfterStructure(p)
	if rerr != nil {
		restoreErr := snap.Restore()
		recoveryErr := error(nil)
		if running, _ := proc.IsRunning(p); !running {
			if _, serr := proc.Start(p, proc.StartOptions{Timeout: 20 * time.Second, SkipMerge: true}); serr != nil {
				recoveryErr = serr
			}
		}
		if restoreErr != nil {
			return nil, errs.Wrap("structure_failed", rerr, "structural change failed (%v); rollback restore also failed: %v", rerr, restoreErr)
		}
		if recoveryErr != nil {
			return nil, errs.Wrap("structure_failed", rerr, "structural change failed and rolled back, but restoring the old core failed: %v (%v)", recoveryErr, rerr)
		}
		return nil, errs.New("structure_failed", "structural change rolled back: %v", rerr)
	}
	warns := append([]string{}, b.Warnings...)
	return &OpResult{Name: name, HotReloaded: hot, Restarted: restarted, Warnings: warns}, nil
}

// Add fetches, validates, and installs a new subscription. Every imported
// subscription is mounted; there is no enabled flag or activation step.
func Add(p paths.Paths, name, src string, opts AddOptions) (*Sub, *configx.BuildResult, *OpResult, error) {
	src = strings.TrimSpace(src)
	name = strings.TrimSpace(name)
	if src == "" {
		return nil, nil, nil, errs.New(errs.CodeUsage, "subscription URL/path is required")
	}
	if name != "" {
		if err := validateName(name); err != nil {
			return nil, nil, nil, err
		}
		if err := reservedSubscriptionName(name); err != nil {
			return nil, nil, nil, err
		}
	}
	mode, err := NormalizeUpdateMode(opts.UpdateMode)
	if err != nil {
		return nil, nil, nil, err
	}
	interval := opts.UpdateIntervalHours
	if interval == 0 {
		interval = DefaultUpdateIntervalHours
	}
	if err := ValidateUpdateIntervalHours(interval); err != nil {
		return nil, nil, nil, err
	}
	if err := validateFilter("filter", opts.Filter); err != nil {
		return nil, nil, nil, err
	}
	if err := validateFilter("exclude_filter", opts.ExcludeFilter); err != nil {
		return nil, nil, nil, err
	}
	sourceType := strings.TrimSpace(opts.SourceType)
	if sourceType == "" {
		sourceType = inferSourceType(src)
	} else if sourceType, err = normalizeSourceType(sourceType); err != nil {
		return nil, nil, nil, err
	}
	if sourceType == SourceRemote && inferSourceType(src) != SourceRemote {
		return nil, nil, nil, errs.New(errs.CodeUsage, "source_type remote requires an http(s) URL")
	}
	if sourceType == SourceLocal && inferSourceType(src) == SourceRemote {
		return nil, nil, nil, errs.New(errs.CodeUsage, "source_type local requires a local path or file:// URL")
	}
	if opts.HeadersSet && len(opts.Headers) == 0 {
		opts.Headers = nil
	}

	var sub *Sub
	var build *configx.BuildResult
	var op *OpResult
	err = withLock(p, func() error {
		meta, err := LoadMeta(p)
		if err != nil {
			return err
		}
		if name != "" {
			if _, exists := meta.Subscriptions[name]; exists {
				return errs.New("already_exists", "subscription %q already exists", name)
			}
		}
		probeSub := &Sub{URL: src, UpdateMode: mode}
		f, usedMode, ferr := fetchWithMode(p, probeSub, "", opts.Headers)
		if ferr != nil {
			return ferr
		}
		ps, verr := validateSubscription(f.data)
		if verr != nil {
			return verr
		}
		autoNamed := name == ""
		if autoNamed {
			name = uniqueAutoName(meta, autoName(f, src))
			if err := validateName(name); err != nil {
				return err
			}
			if err := reservedSubscriptionName(name); err != nil {
				return err
			}
		}
		title := decodeProfileTitle(f.profileTitle)
		snap := snapshotForSubOp(p, name)
		now := time.Now().UTC().Format(time.RFC3339)
		sub = &Sub{
			Name: name, ProfileTitle: title, SourceType: sourceType, URL: src,
			UpdateMode: mode, LastUpdateMode: usedMode, AutoUpdate: opts.AutoUpdate,
			UpdateIntervalHours: interval, Filter: opts.Filter, ExcludeFilter: opts.ExcludeFilter,
			AddedAt: now, LastUpdated: now, LastStatus: "ok",
			SHA256: fsx.SHA256Bytes(f.data), NodeCount: ps.NodeCount, UserInfo: ParseUserInfo(f.headers),
		}
		if opts.HeadersSet {
			hpath, herr := writeHeadersFile(p, name, opts.Headers)
			if herr != nil {
				snap.Restore()
				return errs.Wrap(errs.CodeInternal, herr, "write subscription headers file")
			}
			sub.HeadersFile = hpath
		}
		if err := fsx.AtomicWriteFile(p.ProviderFile(name), f.data, 0o600); err != nil {
			snap.Restore()
			return errs.Wrap(errs.CodeInternal, err, "write provider file")
		}
		meta.Subscriptions[name] = sub
		if err := SaveMeta(p, meta); err != nil {
			snap.Restore()
			return err
		}
		b, berr := configx.Build(p)
		if berr != nil {
			snap.Restore()
			return berr
		}
		if cerr := commitSubscriptionBuild(p, b); cerr != nil {
			snap.Restore()
			return cerr
		}
		build = b
		o, oerr := finishStructure(p, snap, name, b)
		if oerr != nil {
			build = nil
			return oerr
		}
		op = o
		refreshSubAutoNextQuiet(p)
		return nil
	})
	if err != nil {
		return nil, nil, nil, err
	}
	return sub.Redacted(), build, op, nil
}

func loadGroupFragment(p paths.Paths) (*yaml.Node, *yaml.Node, error) {
	path := p.ConfigFragment("proxy-groups.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, errs.Wrap(errs.CodeInternal, err, "read config/proxy-groups.yaml")
	}
	doc, err := yamlutil.Parse(data)
	if err != nil {
		return nil, nil, errs.Wrap(errs.CodeCorrupt, err, "config/proxy-groups.yaml is corrupt")
	}
	root, err := yamlutil.Root(doc)
	if err != nil {
		return nil, nil, errs.Wrap(errs.CodeCorrupt, err, "config/proxy-groups.yaml is corrupt")
	}
	return doc, root, nil
}

func rewriteGroupReferences(root *yaml.Node, oldName, newName string) {
	groups := yamlutil.MapGet(root, "proxy-groups")
	if groups == nil || groups.Kind != yaml.SequenceNode {
		return
	}
	oldSmart, newSmart := configx.SmartGroupName(oldName), configx.SmartGroupName(newName)
	oldPrefix, newPrefix := "["+oldName+"] ", "["+newName+"] "
	for _, g := range groups.Content {
		if g.Kind != yaml.MappingNode {
			continue
		}
		for _, key := range []string{"proxies", "use"} {
			seq := yamlutil.MapGet(g, key)
			if seq == nil || seq.Kind != yaml.SequenceNode {
				continue
			}
			for _, item := range seq.Content {
				if item.Kind != yaml.ScalarNode {
					continue
				}
				switch {
				case item.Value == oldSmart:
					item.Value = newSmart
				case strings.HasPrefix(item.Value, oldPrefix):
					item.Value = newPrefix + strings.TrimPrefix(item.Value, oldPrefix)
				case key == "use" && item.Value == oldName:
					item.Value = newName
				}
			}
		}
		sel := yamlutil.MapGet(g, "default-selected")
		if sel != nil && sel.Kind == yaml.ScalarNode {
			switch {
			case sel.Value == oldSmart:
				sel.Value = newSmart
			case strings.HasPrefix(sel.Value, oldPrefix):
				sel.Value = newPrefix + strings.TrimPrefix(sel.Value, oldPrefix)
			}
		}
	}
}

func filterSelectedToSmart(oldName, newName, selected string) string {
	if selected == configx.SmartGroupName(oldName) || strings.HasPrefix(selected, "["+oldName+"] ") {
		return configx.SmartGroupName(newName)
	}
	return selected
}

// Edit updates subscription metadata. Changing url only updates meta and keeps
// the current provider file/index until an explicit update. Renaming and
// filter changes are transactional structural changes.
func Edit(p paths.Paths, name string, opts EditOptions) (*Sub, *OpResult, error) {
	if err := validateName(name); err != nil {
		return nil, nil, err
	}
	if opts.NewName != "" && opts.NewName != name {
		if err := validateName(opts.NewName); err != nil {
			return nil, nil, err
		}
		if err := reservedSubscriptionName(opts.NewName); err != nil {
			return nil, nil, err
		}
	}
	if opts.URL != nil && strings.TrimSpace(*opts.URL) == "" {
		return nil, nil, errs.New(errs.CodeUsage, "url must not be empty")
	}
	var normalizedMode string
	if opts.UpdateMode != nil {
		var err error
		if normalizedMode, err = NormalizeUpdateMode(*opts.UpdateMode); err != nil {
			return nil, nil, err
		}
	}
	if opts.UpdateIntervalHours != nil {
		if err := ValidateUpdateIntervalHours(*opts.UpdateIntervalHours); err != nil {
			return nil, nil, err
		}
	}
	if opts.Filter != nil {
		if err := validateFilter("filter", *opts.Filter); err != nil {
			return nil, nil, err
		}
	}
	if opts.ExcludeFilter != nil {
		if err := validateFilter("exclude_filter", *opts.ExcludeFilter); err != nil {
			return nil, nil, err
		}
	}
	var normalizedSourceType string
	if opts.SourceType != nil {
		var err error
		if normalizedSourceType, err = normalizeSourceType(*opts.SourceType); err != nil {
			return nil, nil, err
		}
	}
	var sub *Sub
	var op *OpResult
	err := withLock(p, func() error {
		meta, err := LoadMeta(p)
		if err != nil {
			return err
		}
		old, ok := meta.Subscriptions[name]
		if !ok {
			return errs.New(errs.CodeNotFound, "subscription %q not found", name)
		}
		newName := name
		if opts.NewName != "" {
			newName = opts.NewName
		}
		if newName != name {
			if _, exists := meta.Subscriptions[newName]; exists {
				return errs.New("already_exists", "subscription %q already exists", newName)
			}
		}
		changedFilter := opts.Filter != nil && *opts.Filter != old.Filter
		changedExclude := opts.ExcludeFilter != nil && *opts.ExcludeFilter != old.ExcludeFilter
		structural := newName != name || changedFilter || changedExclude
		snap := snapshotForSubOp(p, name, newName)

		cp := *old
		cp.Name = newName
		if opts.URL != nil {
			cp.URL = strings.TrimSpace(*opts.URL)
		}
		if opts.SourceType != nil {
			cp.SourceType = normalizedSourceType
		}
		if opts.UpdateMode != nil {
			cp.UpdateMode = normalizedMode
		}
		if opts.AutoUpdate != nil {
			cp.AutoUpdate = *opts.AutoUpdate
		}
		if opts.UpdateIntervalHours != nil {
			cp.UpdateIntervalHours = *opts.UpdateIntervalHours
		}
		if opts.Filter != nil {
			cp.Filter = *opts.Filter
		}
		if opts.ExcludeFilter != nil {
			cp.ExcludeFilter = *opts.ExcludeFilter
		}
		// Renaming moves the managed headers file too.
		if newName != name && old.HeadersFile != "" {
			if data, rerr := os.ReadFile(old.HeadersFile); rerr == nil {
				newHeadersPath := p.HeaderFile(newName)
				if werr := fsx.AtomicWriteFile(newHeadersPath, data, 0o600); werr != nil {
					snap.Restore()
					return errs.Wrap(errs.CodeInternal, werr, "rename headers file")
				}
				_ = os.Remove(old.HeadersFile)
				cp.HeadersFile = newHeadersPath
			}
		}
		if opts.HeadersSet {
			hpath, herr := writeHeadersFile(p, newName, opts.Headers)
			if herr != nil {
				snap.Restore()
				return errs.Wrap(errs.CodeInternal, herr, "write subscription headers file")
			}
			cp.HeadersFile = hpath
		}
		cp.Headers = nil

		var doc *yaml.Node
		var root *yaml.Node
		if structural {
			var lerr error
			doc, root, lerr = loadGroupFragment(p)
			if lerr != nil {
				snap.Restore()
				return lerr
			}
			if newName != name {
				if data, rerr := os.ReadFile(p.ProviderFile(name)); rerr == nil {
					if werr := fsx.AtomicWriteFile(p.ProviderFile(newName), data, 0o600); werr != nil {
						snap.Restore()
						return errs.Wrap(errs.CodeInternal, werr, "rename provider file")
					}
					_ = os.Remove(p.ProviderFile(name))
				}
				gn := yamlutil.FindGroup(root, "PROXY")
				selBefore := ""
				if gn != nil {
					selBefore = yamlutil.ScalarValue(yamlutil.MapGet(gn, "default-selected"))
				}
				rewriteGroupReferences(root, name, newName)
				if gn != nil {
					if mapped := filterSelectedToSmart(name, newName, selBefore); mapped != selBefore {
						yamlutil.MapSet(gn, "default-selected", yamlutil.StrNode(mapped))
					}
				}
				out, merr := yamlutil.Marshal(doc)
				if merr != nil {
					snap.Restore()
					return errs.Wrap(errs.CodeInternal, merr, "marshal proxy-groups.yaml")
				}
				if werr := fsx.AtomicWriteFile(p.ConfigFragment("proxy-groups.yaml"), out, 0o600); werr != nil {
					snap.Restore()
					return errs.Wrap(errs.CodeInternal, werr, "write proxy-groups.yaml")
				}
			}
		}
		// Commit metadata in memory and on disk.
		if newName != name {
			delete(meta.Subscriptions, name)
		}
		meta.Subscriptions[newName] = &cp
		if err := SaveMeta(p, meta); err != nil {
			snap.Restore()
			return err
		}
		if !structural {
			// Save either metadata only or (if only provider paths changed? no)
			// no runtime rewrite is required. The captured snapshot is unused.
			sub = &cp
			op = &OpResult{Name: newName}
			refreshSubAutoNextQuiet(p)
			return nil
		}
		b, berr := configx.Build(p)
		if berr != nil {
			snap.Restore()
			return berr
		}
		if cerr := commitSubscriptionBuild(p, b); cerr != nil {
			snap.Restore()
			return cerr
		}
		o, oerr := finishStructure(p, snap, newName, b)
		if oerr != nil {
			return oerr
		}
		sub = &cp
		op = o
		if newName != name {
			if merr := moveSubAutoEntryLocked(p, name, newName); merr != nil {
				opLog(p, "sub-auto-update", "state_move_failed error=%s", merr.Error())
			}
		}
		refreshSubAutoNextQuiet(p)
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return sub.Redacted(), op, nil
}

// Remove deletes a subscription from meta, provider files and the generated
// runtime layout. Deleting the selected subscription falls back to the first
// remaining Smart group, or DIRECT if none remain.
func Remove(p paths.Paths, name string) (*OpResult, error) {
	if err := validateName(name); err != nil {
		return nil, err
	}
	var op *OpResult
	err := withLock(p, func() error {
		meta, err := LoadMeta(p)
		if err != nil {
			return err
		}
		removed, exists := meta.Subscriptions[name]
		if !exists {
			return errs.New(errs.CodeNotFound, "subscription %q not found", name)
		}
		snap := snapshotForSubOp(p, name)
		doc, root, err := loadGroupFragment(p)
		if err != nil {
			return err
		}
		remaining := make([]string, 0, len(meta.Subscriptions)-1)
		for n := range meta.Subscriptions {
			if n != name {
				remaining = append(remaining, n)
			}
		}
		sort.Strings(remaining)
		fallback := "DIRECT"
		if len(remaining) > 0 {
			fallback = configx.SmartGroupName(remaining[0])
		}
		gn := yamlutil.FindGroup(root, "PROXY")
		changed := false
		if gn != nil {
			sel := yamlutil.ScalarValue(yamlutil.MapGet(gn, "default-selected"))
			if sel == configx.SmartGroupName(name) || strings.HasPrefix(sel, "["+name+"] ") {
				yamlutil.MapSet(gn, "default-selected", yamlutil.StrNode(fallback))
				changed = true
			}
		}
		if changed {
			out, merr := yamlutil.Marshal(doc)
			if merr != nil {
				return errs.Wrap(errs.CodeInternal, merr, "marshal proxy-groups.yaml")
			}
			if werr := fsx.AtomicWriteFile(p.ConfigFragment("proxy-groups.yaml"), out, 0o600); werr != nil {
				return errs.Wrap(errs.CodeInternal, werr, "write proxy-groups.yaml")
			}
		}
		delete(meta.Subscriptions, name)
		if err := SaveMeta(p, meta); err != nil {
			snap.Restore()
			return err
		}
		_ = os.Remove(p.ProviderFile(name))
		if removed.HeadersFile != "" {
			_ = os.Remove(removed.HeadersFile)
		}
		// Header files are captured by the snapshot; only remove after success
		// path is reached. Their path was derived from the deleted entry.
		b, berr := configx.Build(p)
		if berr != nil {
			snap.Restore()
			return berr
		}
		if cerr := commitSubscriptionBuild(p, b); cerr != nil {
			snap.Restore()
			return cerr
		}
		o, oerr := finishStructure(p, snap, name, b)
		if oerr != nil {
			return oerr
		}
		op = o
		if merr := moveSubAutoEntryLocked(p, name, ""); merr != nil {
			opLog(p, "sub-auto-update", "state_remove_failed error=%s", merr.Error())
		}
		refreshSubAutoNextQuiet(p)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return op, nil
}

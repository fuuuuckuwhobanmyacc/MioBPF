package subx

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"mihomoctl/internal/configx"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/logx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/redact"
)

type UpdateResult struct {
	Name             string    `json:"name"`
	OK               bool      `json:"ok"`
	Error            string    `json:"error,omitempty"`
	Warnings         []string  `json:"warnings,omitempty"`
	NodeCount        int       `json:"node_count,omitempty"`
	UserInfo         *UserInfo `json:"userinfo,omitempty"`
	DefaultFallbacks []string  `json:"default_fallbacks,omitempty"`
	HotReloaded      bool      `json:"hot_reloaded,omitempty"`
	RolledBack       bool      `json:"rolled_back,omitempty"`
	LastUpdateMode   string    `json:"last_update_mode,omitempty"`
}

func opLog(p paths.Paths, scope, format string, args ...any) {
	_ = logx.AppendLine(p.OperationLog(), logx.Event(scope, format, args...), logx.DefaultMaxBytes, logx.DefaultKeep)
}

func reloadProvider(p paths.Paths, name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return proc.Client(p).UpdateProxyProvider(ctx, name)
}

// recordFailure updates only the diagnostic meta fields. last_updated refers to
// the last successful content update and is intentionally left untouched.
func recordFailure(p paths.Paths, name string, cause error, usedMode string) {
	meta, err := LoadMeta(p)
	if err != nil {
		opLog(p, "subscription", "update name=%q mode=%s failure-meta-unreadable=%v cause=%s", name, usedMode, err, redact.String(cause.Error()))
		return
	}
	if sub, ok := meta.Subscriptions[name]; ok {
		sub.LastStatus = "error"
		sub.LastError = redact.String(cause.Error())
		if usedMode != "" {
			sub.LastUpdateMode = usedMode
		}
		_ = SaveMeta(p, meta)
	}
	opLog(p, "subscription", "update name=%q mode=%s result=error error=%s", name, usedMode, redact.String(cause.Error()))
}

// preparedUpdate is the result of the unlocked network+parse phase. It holds
// only in-memory data; no files have been touched yet. The commit phase takes
// the CLI lock, re-checks the subscription still exists, then writes and
// hot-reloads atomically.
type preparedUpdate struct {
	name         string
	override     string
	data         []byte
	headers      string
	profileTitle string
	usedMode     string
	ps           *parsedSub
}

// prepareUpdate performs the slow, read-only work (load meta, fetch over the
// network, validate YAML) with NO lock held, so multiple subscriptions can be
// prepared concurrently. It never writes any file.
func prepareUpdate(p paths.Paths, name, overrideMode string) (*preparedUpdate, error) {
	if err := validateName(name); err != nil {
		return nil, err
	}
	if strings.TrimSpace(overrideMode) != "" {
		if _, err := NormalizeUpdateMode(overrideMode); err != nil {
			return nil, err
		}
	}
	meta, err := LoadMeta(p)
	if err != nil {
		return nil, err
	}
	sub, exists := meta.Subscriptions[name]
	if !exists {
		return nil, errs.New(errs.CodeNotFound, "subscription %q not found", name)
	}
	headers, err := loadHeadersFor(p, sub)
	if err != nil {
		return nil, err
	}
	f, usedMode, ferr := fetchWithMode(p, sub, overrideMode, headers)
	if ferr != nil {
		return &preparedUpdate{name: name, usedMode: usedMode}, ferr
	}
	ps, verr := validateSubscription(f.data)
	if verr != nil {
		return &preparedUpdate{name: name, usedMode: usedMode}, verr
	}
	return &preparedUpdate{
		name:         name,
		override:     overrideMode,
		data:         f.data,
		headers:      f.headers,
		profileTitle: f.profileTitle,
		usedMode:     usedMode,
		ps:           ps,
	}, nil
}

// commitUpdate applies a prepared update under the CLI lock. It re-reads meta
// and verifies the subscription still exists before writing anything, so a
// concurrent delete during the fetch phase cannot be resurrected.
func commitUpdate(p paths.Paths, prep *preparedUpdate) (*UpdateResult, error) {
	res := &UpdateResult{Name: prep.name}
	err := withLock(p, func() error {
		meta, err := LoadMeta(p)
		if err != nil {
			return err
		}
		sub, exists := meta.Subscriptions[prep.name]
		if !exists {
			return errs.New(errs.CodeNotFound, "subscription %q was removed during update; not re-creating it", prep.name)
		}
		usedMode := prep.usedMode

		snap := snapshotForSubOp(p, prep.name)
		rollback := func(cause error) error {
			if rerr := snap.Restore(); rerr != nil {
				res.Warnings = append(res.Warnings, "rollback restore issue: "+redact.String(rerr.Error()))
			}
			recordFailure(p, prep.name, cause, usedMode)
			res.RolledBack = true
			res.OK = false
			res.Error = redact.String(cause.Error())
			res.LastUpdateMode = usedMode
			return cause
		}
		if err := fsx.AtomicWriteFile(p.ProviderFile(prep.name), prep.data, 0o600); err != nil {
			return rollback(err)
		}
		// Existing-subscription updates only patch the provider file. BuildFast
		// merges fragments and rebuilds the runtime/index without running
		// `mihomo -t`; validateSubscription already guaranteed parseable YAML
		// with non-empty unique proxies, and a PUT failure below rolls back.
		b, berr := configx.BuildFast(p)
		if berr != nil {
			return rollback(berr)
		}
		res.Warnings = append(res.Warnings, b.Warnings...)
		if cerr := commitSubscriptionBuild(p, b); cerr != nil {
			return rollback(cerr)
		}
		now := time.Now().UTC().Format(time.RFC3339)
		sub.LastUpdated = now
		sub.LastStatus = "ok"
		sub.LastError = ""
		sub.LastUpdateMode = usedMode
		sub.SHA256 = fsx.SHA256Bytes(prep.data)
		sub.NodeCount = prep.ps.NodeCount
		if ui := ParseUserInfo(prep.headers); ui != nil {
			sub.UserInfo = ui
		}
		if title := decodeProfileTitle(prep.profileTitle); title != "" {
			sub.ProfileTitle = title
		}
		if err := SaveMeta(p, meta); err != nil {
			return rollback(err)
		}
		if running, _ := proc.IsRunning(p); running {
			if err := reloadProvider(p, prep.name); err != nil {
				return rollback(err)
			}
			res.HotReloaded = true
		}
		res.OK = true
		res.NodeCount = sub.NodeCount
		res.UserInfo = sub.UserInfo
		res.LastUpdateMode = usedMode
		// A successful manual OR automatic refresh clears any failure backoff
		// for this subscription and recomputes the shared next epoch.
		if nerr := clearSubAutoBackoffLocked(p, prep.name, time.Now().UTC()); nerr != nil {
			res.Warnings = append(res.Warnings, "sub auto-update state: "+redact.String(nerr.Error()))
		}
		opLog(p, "subscription", "update name=%q mode=%s result=ok nodes=%d hot_reloaded=%t validated=false", prep.name, usedMode, sub.NodeCount, res.HotReloaded)
		return nil
	})
	if err != nil {
		if res.Error == "" {
			res.Error = redact.String(err.Error())
		}
		return res, err
	}
	return res, nil
}

// UpdateOne refreshes one subscription transactionally. On any failure the old
// provider file, runtime config, index, node selection and metadata survive.
// overrideMode is a one-shot transport override and never changes update_mode.
func UpdateOne(p paths.Paths, name, overrideMode string) (*UpdateResult, error) {
	prep, err := prepareUpdate(p, name, overrideMode)
	if err != nil {
		res := &UpdateResult{Name: name, OK: false, Error: redact.String(err.Error()), LastUpdateMode: ""}
		if prep != nil {
			res.LastUpdateMode = prep.usedMode
		}
		// Failure bookkeeping writes meta, so serialize it under the lock.
		_ = withLock(p, func() error { recordFailure(p, name, err, res.LastUpdateMode); return nil })
		return res, err
	}
	return commitUpdate(p, prep)
}

// UpdateAll refreshes every imported subscription. Network fetch + YAML parse
// run concurrently (bounded), while all file writes/meta commits run serially
// under the CLI lock so they cannot clobber each other. Failures are isolated
// per item. Manual sub update all intentionally updates all records regardless
// of their auto_update preference.
func UpdateAll(p paths.Paths, overrideMode string) ([]*UpdateResult, error) {
	if strings.TrimSpace(overrideMode) != "" {
		if _, err := NormalizeUpdateMode(overrideMode); err != nil {
			return nil, err
		}
	}
	meta, err := LoadMeta(p)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(meta.Subscriptions))
	for n := range meta.Subscriptions {
		names = append(names, n)
	}
	sort.Strings(names)

	const workers = 3
	jobs := make(chan int)
	preps := make([]*preparedUpdate, len(names))
	prepErrs := make([]error, len(names))
	var wg sync.WaitGroup
	for i := 0; i < workers && i < len(names); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				preps[idx], prepErrs[idx] = prepareUpdate(p, names[idx], overrideMode)
			}
		}()
	}
	for i := range names {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	results := make([]*UpdateResult, 0, len(names))
	for i, n := range names {
		if prepErrs[i] != nil {
			mode := ""
			if preps[i] != nil {
				mode = preps[i].usedMode
			}
			res := &UpdateResult{Name: n, OK: false, Error: redact.String(prepErrs[i].Error()), LastUpdateMode: mode}
			_ = withLock(p, func() error { recordFailure(p, n, prepErrs[i], mode); return nil })
			results = append(results, res)
			continue
		}
		res, _ := commitUpdate(p, preps[i])
		if res == nil {
			res = &UpdateResult{Name: n, OK: false, Error: "update failed"}
		}
		results = append(results, res)
	}
	return results, nil
}

var _ = fmt.Sprint

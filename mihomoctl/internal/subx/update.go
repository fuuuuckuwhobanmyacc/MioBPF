package subx

import (
	"context"
	"fmt"
	"sort"
	"strings"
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

// UpdateOne refreshes one subscription transactionally. On any failure the old
// provider file, runtime config, index, node selection and metadata survive.
// overrideMode is a one-shot transport override and never changes update_mode.
func UpdateOne(p paths.Paths, name, overrideMode string) (*UpdateResult, error) {
	if err := validateName(name); err != nil {
		return nil, err
	}
	if strings.TrimSpace(overrideMode) != "" {
		if _, err := NormalizeUpdateMode(overrideMode); err != nil {
			return nil, err
		}
	}
	var res *UpdateResult
	err := withLock(p, func() error {
		var uerr error
		res, uerr = updateOneLocked(p, name, overrideMode)
		if uerr != nil {
			if res == nil {
				res = &UpdateResult{Name: name}
			}
			return uerr
		}
		return nil
	})
	if err != nil {
		if res == nil {
			res = &UpdateResult{Name: name, OK: false, Error: redact.String(err.Error())}
		}
		if res.Error == "" {
			res.Error = redact.String(err.Error())
		}
		return res, err
	}
	return res, err
}

func updateOneLocked(p paths.Paths, name, overrideMode string) (*UpdateResult, error) {
	res := &UpdateResult{Name: name}
	meta, err := LoadMeta(p)
	if err != nil {
		return res, err
	}
	sub, exists := meta.Subscriptions[name]
	if !exists {
		return res, errs.New(errs.CodeNotFound, "subscription %q not found", name)
	}
	headers, err := loadHeadersFor(p, sub)
	if err != nil {
		recordFailure(p, name, err, sub.LastUpdateMode)
		res.Error = redact.String(err.Error())
		return res, err
	}
	f, usedMode, ferr := fetchWithMode(p, sub, overrideMode, headers)
	if ferr != nil {
		recordFailure(p, name, ferr, usedMode)
		res.Error = redact.String(ferr.Error())
		res.LastUpdateMode = usedMode
		return res, ferr
	}
	ps, verr := validateSubscription(f.data)
	if verr != nil {
		recordFailure(p, name, verr, usedMode)
		res.Error = redact.String(verr.Error())
		res.LastUpdateMode = usedMode
		return res, verr
	}

	snap := snapshotForSubOp(p, name)
	rollback := func(cause error) error {
		if rerr := snap.Restore(); rerr != nil {
			res.Warnings = append(res.Warnings, "rollback restore issue: "+redact.String(rerr.Error()))
		}
		recordFailure(p, name, cause, usedMode)
		res.RolledBack = true
		res.OK = false
		res.Error = redact.String(cause.Error())
		res.LastUpdateMode = usedMode
		return cause
	}
	if err := fsx.AtomicWriteFile(p.ProviderFile(name), f.data, 0o600); err != nil {
		return res, rollback(err)
	}
	b, berr := configx.Build(p)
	if berr != nil {
		return res, rollback(berr)
	}
	warnings := append([]string{}, b.Warnings...)
	res.Warnings = append(res.Warnings, warnings...)
	if cerr := commitSubscriptionBuild(p, b); cerr != nil {
		return res, rollback(cerr)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	sub.LastUpdated = now
	sub.LastStatus = "ok"
	sub.LastError = ""
	sub.LastUpdateMode = usedMode
	sub.SHA256 = fsx.SHA256Bytes(f.data)
	sub.NodeCount = ps.NodeCount
	if ui := ParseUserInfo(f.headers); ui != nil {
		sub.UserInfo = ui
	}
	if title := decodeProfileTitle(f.profileTitle); title != "" {
		sub.ProfileTitle = title
	}
	if err := SaveMeta(p, meta); err != nil {
		return res, rollback(err)
	}
	if running, _ := proc.IsRunning(p); running {
		if err := reloadProvider(p, name); err != nil {
			return res, rollback(err)
		}
		res.HotReloaded = true
	}
	res.OK = true
	res.NodeCount = sub.NodeCount
	res.UserInfo = sub.UserInfo
	res.LastUpdateMode = usedMode
	opLog(p, "subscription", "update name=%q mode=%s result=ok nodes=%d hot_reloaded=%t", name, usedMode, sub.NodeCount, res.HotReloaded)
	return res, nil
}

// UpdateAll refreshes every imported subscription; failures are isolated per
// item. Manual sub update all intentionally updates all records regardless of
// their auto_update preference.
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
	results := make([]*UpdateResult, 0, len(names))
	for _, n := range names {
		res, _ := UpdateOne(p, n, overrideMode)
		if res == nil {
			res = &UpdateResult{Name: n, OK: false, Error: "update failed"}
		}
		results = append(results, res)
	}
	return results, nil
}

var _ = fmt.Sprint

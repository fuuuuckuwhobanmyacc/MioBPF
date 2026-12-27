package rulesx

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/logx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/regionx"
)

const (
	// AutoUpdateInterval is the minimum spacing between successful checks.
	AutoUpdateInterval = 24 * time.Hour
	AutoUpdateSchema   = 1
	autoLockStale      = 300 * time.Second
)

// AutoUpdateBackoffHours is the failure backoff ladder (1h -> 2h -> 4h -> 6h cap).
var AutoUpdateBackoffHours = []int{1, 2, 4, 6}

var autoNow = time.Now

type RuleAutoState struct {
	LastUpdated string `json:"last_updated,omitempty"`
	LastAttempt string `json:"last_attempt,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	Mode        string `json:"mode,omitempty"`
	Unchanged   bool   `json:"unchanged,omitempty"`
	Changed     bool   `json:"changed,omitempty"`
	LastError   string `json:"last_error,omitempty"`
}

type AutoState struct {
	Schema      int                      `json:"schema"`
	LastUpdated string                   `json:"last_updated,omitempty"`
	LastAttempt string                   `json:"last_attempt,omitempty"`
	NextAttempt int64                    `json:"next_attempt"`
	FailCount   int                      `json:"fail_count,omitempty"`
	LastError   string                   `json:"last_error,omitempty"`
	Rules       map[string]RuleAutoState `json:"rules,omitempty"`
}

// DueOutcome is the JSON result of `rules update --if-due`.
type DueOutcome struct {
	OK          bool            `json:"ok"`
	Skipped     string          `json:"skipped,omitempty"`
	Results     []*UpdateResult `json:"results,omitempty"`
	NextAttempt string          `json:"next_attempt,omitempty"`
	FailCount   int             `json:"fail_count,omitempty"`
	LastError   string          `json:"last_error,omitempty"`
}

func isoTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// ReadAutoUpdateEnabled mirrors readAutostart: a missing
// config/rules-auto-update.conf means enabled; only an explicit "off" disables.
func ReadAutoUpdateEnabled(p paths.Paths) (enabled, persisted bool, err error) {
	data, err := os.ReadFile(p.RulesAutoUpdateConf())
	if err != nil {
		if os.IsNotExist(err) {
			return true, false, nil
		}
		return true, false, err
	}
	return !strings.EqualFold(strings.TrimSpace(string(data)), "off"), true, nil
}

func WriteAutoUpdateEnabled(p paths.Paths, enabled bool) error {
	if err := os.MkdirAll(p.ConfigDir(), 0o755); err != nil {
		return err
	}
	value := "off\n"
	if enabled {
		value = "on\n"
	}
	return fsx.AtomicWriteFile(p.RulesAutoUpdateConf(), []byte(value), 0o600)
}

// SetAutoUpdateEnabled persists the toggle and creates the 24h baseline on a
// fresh install that has no state yet.
func SetAutoUpdateEnabled(p paths.Paths, enabled bool) (changed bool, err error) {
	before, _, _ := ReadAutoUpdateEnabled(p)
	if err := WriteAutoUpdateEnabled(p, enabled); err != nil {
		return false, err
	}
	if enabled {
		if _, berr := EnsureAutoBaseline(p); berr != nil {
			return before != enabled, berr
		}
	}
	return before != enabled, nil
}

func LoadAutoState(p paths.Paths) (*AutoState, bool, error) {
	data, err := os.ReadFile(p.RulesAutoUpdateState())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	var st AutoState
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, false, errs.Wrap(errs.CodeCorrupt, err, "data/rules-auto-update.json is corrupt")
	}
	if st.Schema == 0 {
		st.Schema = AutoUpdateSchema
	}
	if st.Rules == nil {
		st.Rules = map[string]RuleAutoState{}
	}
	return &st, true, nil
}

func SaveAutoState(p paths.Paths, st *AutoState) error {
	st.Schema = AutoUpdateSchema
	if st.Rules == nil {
		st.Rules = map[string]RuleAutoState{}
	}
	if err := os.MkdirAll(filepath.Dir(p.RulesAutoUpdateState()), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := fsx.AtomicWriteFile(p.RulesAutoUpdateState(), data, 0o600); err != nil {
		return err
	}
	next := strconv.FormatInt(st.NextAttempt, 10) + "\n"
	return fsx.AtomicWriteFile(p.RulesAutoUpdateNext(), []byte(next), 0o600)
}

// EnsureAutoBaseline writes a fresh state with next_attempt = now + the active
// region's cycle (task #047: ru=3h, others=24h) when no valid state exists
// (first install/upgrade). Existing state is preserved.
func EnsureAutoBaseline(p paths.Paths) (created bool, err error) {
	if _, exists, lerr := LoadAutoState(p); lerr == nil && exists {
		return false, nil
	}
	now := autoNow()
	region, _ := regionx.LoadRegion(p)
	st := &AutoState{
		Schema:      AutoUpdateSchema,
		NextAttempt: now.Add(regionx.AutoUpdateInterval(region)).Unix(),
		Rules:       map[string]RuleAutoState{},
	}
	if err := SaveAutoState(p, st); err != nil {
		return false, err
	}
	return true, nil
}

func AutoUpdateStatus(p paths.Paths) map[string]any {
	enabled, persisted, cerr := ReadAutoUpdateEnabled(p)
	region, _ := regionx.LoadRegion(p)
	out := map[string]any{
		"enabled":        enabled,
		"persisted":      persisted,
		"conf":           p.RulesAutoUpdateConf(),
		"region":         region,
		"interval_hours": int(regionx.AutoUpdateInterval(region) / time.Hour),
		"backoff_hours":  AutoUpdateBackoffHours,
	}
	if cerr != nil {
		out["conf_error"] = cerr.Error()
	}
	st, exists, serr := LoadAutoState(p)
	if serr != nil {
		out["state_error"] = serr.Error()
	} else if exists {
		out["last_updated"] = st.LastUpdated
		out["last_attempt"] = st.LastAttempt
		out["next_attempt"] = isoTime(time.Unix(st.NextAttempt, 0))
		out["next_attempt_epoch"] = st.NextAttempt
		out["fail_count"] = st.FailCount
		if st.LastError != "" {
			out["last_error"] = st.LastError
		}
		out["rules"] = st.Rules
	}
	return out
}

func autoBackoff(failCount int) time.Duration {
	if failCount < 1 {
		failCount = 1
	}
	idx := failCount - 1
	if idx >= len(AutoUpdateBackoffHours) {
		idx = len(AutoUpdateBackoffHours) - 1
	}
	return time.Duration(AutoUpdateBackoffHours[idx]) * time.Hour
}

func skippedDue(reason string, st *AutoState) *DueOutcome {
	out := &DueOutcome{OK: true, Skipped: reason}
	if st != nil {
		out.NextAttempt = isoTime(time.Unix(st.NextAttempt, 0))
		out.FailCount = st.FailCount
		out.LastError = st.LastError
	}
	return out
}

// UpdateDue performs the scheduled rule refresh when enabled, due and the core
// is running/reachable. It downloads without holding the global CLI lock, uses
// a non-blocking auto lock to prevent concurrent triggers, then rechecks due
// state and core/stop guards under the global lock before writing anything.
func UpdateDue(p paths.Paths) (*DueOutcome, error) {
	return updateDue(p, autoNow(), defaultRuntimeOps)
}

type ruleFetch struct {
	name string
	data []byte
	mode string
	err  error
}

func updateDue(p paths.Paths, now time.Time, ops runtimeOps) (*DueOutcome, error) {
	enabled, _, cerr := ReadAutoUpdateEnabled(p)
	if cerr != nil {
		return nil, errs.Wrap(errs.CodeInternal, cerr, "read rules-auto-update.conf")
	}
	if !enabled {
		return skippedDue("disabled", nil), nil
	}
	st, exists, err := LoadAutoState(p)
	if err != nil || !exists {
		if _, berr := EnsureAutoBaseline(p); berr != nil {
			return nil, errs.Wrap(errs.CodeInternal, berr, "write rules-auto-update state")
		}
		return skippedDue("baseline", nil), nil
	}
	nowSec := now.Unix()
	if nowSec < st.NextAttempt {
		return skippedDue("not_due", st), nil
	}
	running, _ := ops.running(p)
	if !running || ops.isStopped(p) {
		return skippedDue("core_stopped", st), nil
	}
	if !ops.isReachable(p) {
		return skippedDue("core_unreachable", st), nil
	}

	autoLock, aerr := fsx.TryAcquireLock(p.RulesAutoLock(), autoLockStale)
	if aerr != nil {
		return nil, errs.Wrap(errs.CodeInternal, aerr, "acquire rules auto-update lock")
	}
	if autoLock == nil {
		return skippedDue("busy", st), nil
	}
	defer autoLock.Release()

	// Task #047: auto-update is limited to the active region (ru providers when a
	// non-cn region is selected, default cn sources otherwise).
	sources, serr := ActiveSources(p)
	if serr != nil {
		return nil, serr
	}
	names := make([]string, 0, len(sources))
	for n := range sources {
		names = append(names, n)
	}
	sort.Strings(names)

	// Phase 1: download + validate with no global lock held.
	items := make([]ruleFetch, 0, len(names))
	for _, n := range names {
		src, ok := sources[n]
		if !ok {
			items = append(items, ruleFetch{name: n, err: errs.New(errs.CodeNotFound, "no update source configured for rule %q", n)})
			continue
		}
		data, mode, ferr := fetchRule(p, src.URL, src.SHA256, true)
		items = append(items, ruleFetch{name: n, data: data, mode: mode, err: ferr})
	}
	// A user stop during the download aborts silently with no state/backoff.
	if ops.isStopped(p) {
		return skippedDue("core_stopped", st), nil
	}
	if runningNow, _ := ops.running(p); !runningNow {
		return skippedDue("core_stopped", st), nil
	}

	// Phase 2: take the global CLI lock briefly; if busy, skip without state.
	glock, gerr := fsx.TryAcquireLock(p.LockFile(), 120*time.Second)
	if gerr != nil {
		return nil, errs.Wrap(errs.CodeInternal, gerr, "acquire CLI lock")
	}
	if glock == nil {
		return skippedDue("busy", st), nil
	}
	defer glock.Release()

	// Recheck everything under the lock: another path may have updated already.
	enabled2, _, cerr2 := ReadAutoUpdateEnabled(p)
	if cerr2 != nil {
		return nil, errs.Wrap(errs.CodeInternal, cerr2, "read rules-auto-update.conf")
	}
	if !enabled2 {
		return skippedDue("disabled", nil), nil
	}
	st2, exists2, lerr := LoadAutoState(p)
	if lerr != nil || !exists2 {
		if _, berr := EnsureAutoBaseline(p); berr != nil {
			return nil, errs.Wrap(errs.CodeInternal, berr, "write rules-auto-update state")
		}
		return skippedDue("baseline", nil), nil
	}
	st = st2
	if nowSec < st.NextAttempt {
		return skippedDue("not_due", st), nil
	}
	if runningNow, _ := ops.running(p); !runningNow || ops.isStopped(p) {
		return skippedDue("core_stopped", st), nil
	}
	if !ops.isReachable(p) {
		return skippedDue("core_unreachable", st), nil
	}
	bypassSets := map[string]bool{}
	if sets, berr := ops.bypassRuleSets(p); berr == nil {
		bypassSets = sets
	} else {
		// Without bypass metadata we cannot safely decide restart vs hot reload.
		msg := redact.String(berr.Error())
		nowISO := isoTime(now)
		st.LastAttempt = nowISO
		st.FailCount++
		st.LastError = msg
		st.NextAttempt = now.Add(autoBackoff(st.FailCount)).Unix()
		if werr := SaveAutoState(p, st); werr != nil {
			return nil, errs.Wrap(errs.CodeInternal, werr, "write rules-auto-update state")
		}
		return &DueOutcome{OK: false, NextAttempt: isoTime(time.Unix(st.NextAttempt, 0)), FailCount: st.FailCount, LastError: st.LastError}, nil
	}

	// Phase 3: apply changed rules and record per-rule results.
	nowISO := isoTime(now)
	results := make([]*UpdateResult, 0, len(items))
	failures := []string{}
	stoppedDuringApply := false
	for _, it := range items {
		if it.err != nil {
			msg := redact.String(it.err.Error())
			res := &UpdateResult{Name: it.name, OK: false, Error: msg}
			results = append(results, res)
			failures = append(failures, it.name+": "+msg)
			continue
		}
		res, aerr := applyDownloaded(p, it.name, it.data, true, bypassSets[it.name], ops)
		if res == nil {
			res = &UpdateResult{Name: it.name}
		}
		res.Mode = it.mode
		if aerr != nil {
			if errors.Is(aerr, proc.ErrStoppedByUser) || ops.isStopped(p) {
				if res.Error == "" {
					res.Error = redact.String(aerr.Error())
				}
				res.OK = false
				results = append(results, res)
				stoppedDuringApply = true
				break
			}
			if res.Error == "" {
				res.Error = redact.String(aerr.Error())
			}
			res.OK = false
			results = append(results, res)
			failures = append(failures, it.name+": "+res.Error)
			continue
		}
		results = append(results, res)
	}
	if stoppedDuringApply {
		// No state/backoff change: next start's watch retries immediately.
		return &DueOutcome{OK: true, Skipped: "core_stopped", Results: results, NextAttempt: isoTime(time.Unix(st.NextAttempt, 0)), FailCount: st.FailCount}, nil
	}

	if st.Rules == nil {
		st.Rules = map[string]RuleAutoState{}
	}
	ok := len(failures) == 0
	failedResults := map[string]string{}
	for _, r := range results {
		if !r.OK {
			failedResults[r.Name] = r.Error
			continue
		}
		rs := st.Rules[r.Name]
		rs.LastUpdated = nowISO
		rs.LastAttempt = nowISO
		rs.SHA256 = r.SHA256
		rs.Mode = r.Mode
		rs.Unchanged = r.Unchanged
		rs.Changed = !r.Unchanged
		rs.LastError = ""
		st.Rules[r.Name] = rs
	}
	st.LastAttempt = nowISO
	if ok {
		st.LastUpdated = nowISO
		region, _ := regionx.LoadRegion(p)
		st.NextAttempt = now.Add(regionx.AutoUpdateInterval(region)).Unix()
		st.FailCount = 0
		st.LastError = ""
	} else {
		for _, r := range results {
			if r.OK {
				continue
			}
			rs := st.Rules[r.Name]
			rs.LastAttempt = nowISO
			rs.LastError = failedResults[r.Name]
			st.Rules[r.Name] = rs
		}
		st.FailCount++
		st.LastError = strings.Join(failures, "; ")
		if len(st.LastError) > 512 {
			st.LastError = st.LastError[:512]
		}
		st.NextAttempt = now.Add(autoBackoff(st.FailCount)).Unix()
	}
	if werr := SaveAutoState(p, st); werr != nil {
		return nil, errs.Wrap(errs.CodeInternal, werr, "write rules-auto-update state")
	}
	updated, unchanged, failed := 0, 0, 0
	for _, r := range results {
		switch {
		case !r.OK:
			failed++
		case r.Unchanged:
			unchanged++
		default:
			updated++
		}
	}
	_ = logx.AppendLine(
		p.OperationLog(),
		logx.Event("rules-auto-update", "ok=%t updated=%d unchanged=%d failed=%d next=%s fail_count=%d", ok, updated, unchanged, failed, isoTime(time.Unix(st.NextAttempt, 0)), st.FailCount),
		logx.DefaultMaxBytes,
		logx.DefaultKeep,
	)
	return &DueOutcome{
		OK:          ok,
		Results:     results,
		NextAttempt: isoTime(time.Unix(st.NextAttempt, 0)),
		FailCount:   st.FailCount,
		LastError:   st.LastError,
	}, nil
}

package subx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/redact"
)

const (
	// SubAutoStateSchema is the on-disk schema of data/sub-auto-update.json.
	SubAutoStateSchema = 1
	subAutoLockStale   = 300 * time.Second
)

// SubAutoBackoffHours mirrors the existing auto-update ladder used by offline
// rule sets: 1h -> 2h -> 4h -> 6h (cap).
var SubAutoBackoffHours = []int{1, 2, 4, 6}

// subAutoNow is replaceable in tests.
var subAutoNow = time.Now

// SubAutoEntry is the failure/backoff bookkeeping for one subscription.
// next_attempt is only set while a failure is being backed off; the normal
// schedule is always derived from Sub.LastUpdated + UpdateIntervalHours.
type SubAutoEntry struct {
	FailCount         int    `json:"fail_count,omitempty"`
	LastAttempt       string `json:"last_attempt,omitempty"`
	LastSuccess       string `json:"last_success,omitempty"`
	NextAttempt       int64  `json:"next_attempt,omitempty"`
	LastErrorCategory string `json:"last_error_category,omitempty"`
	LastError         string `json:"last_error,omitempty"`
}

type SubAutoState struct {
	Schema        int                     `json:"schema"`
	Subscriptions map[string]SubAutoEntry `json:"subscriptions,omitempty"`
}

// SubAutoDueOutcome is the JSON result of `sub update --if-due`.
type SubAutoDueOutcome struct {
	OK               bool            `json:"ok"`
	Skipped          string          `json:"skipped,omitempty"`
	Results          []*UpdateResult `json:"results,omitempty"`
	Succeeded        int             `json:"succeeded"`
	Failed           int             `json:"failed"`
	NextAttempt      string          `json:"next_attempt,omitempty"`
	NextAttemptEpoch int64           `json:"next_attempt_epoch,omitempty"`
}

func LoadSubAutoState(p paths.Paths) (*SubAutoState, bool, error) {
	st := &SubAutoState{Schema: SubAutoStateSchema, Subscriptions: map[string]SubAutoEntry{}}
	data, err := os.ReadFile(p.SubAutoUpdateState())
	if err != nil {
		if os.IsNotExist(err) {
			return st, false, nil
		}
		return nil, false, err
	}
	if err := json.Unmarshal(data, st); err != nil {
		return nil, false, errs.Wrap(errs.CodeCorrupt, err, "data/sub-auto-update.json is corrupt")
	}
	if st.Schema == 0 {
		st.Schema = SubAutoStateSchema
	}
	if st.Schema != SubAutoStateSchema {
		return nil, false, errs.New(errs.CodeCorrupt, "data/sub-auto-update.json schema %d is not supported", st.Schema)
	}
	if st.Subscriptions == nil {
		st.Subscriptions = map[string]SubAutoEntry{}
	}
	return st, true, nil
}

func saveSubAutoState(p paths.Paths, st *SubAutoState) error {
	st.Schema = SubAutoStateSchema
	if st.Subscriptions == nil {
		st.Subscriptions = map[string]SubAutoEntry{}
	}
	if err := os.MkdirAll(filepath.Dir(p.SubAutoUpdateState()), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return fsx.AtomicWriteFile(p.SubAutoUpdateState(), append(data, '\n'), 0o600)
}

func subAutoInterval(sub *Sub) time.Duration {
	h := sub.UpdateIntervalHours
	if h < MinUpdateIntervalHours || h > MaxUpdateIntervalHours {
		h = DefaultUpdateIntervalHours
	}
	return time.Duration(h) * time.Hour
}

// subAutoDueAt returns the Unix second at which sub becomes due. Missing or
// invalid last_updated is treated as immediately due (1 rather than 0: 0 in
// sub-auto-update.next means "no auto subscriptions").
func subAutoDueAt(sub *Sub, entry SubAutoEntry) int64 {
	due := int64(1)
	if ts := strings.TrimSpace(sub.LastUpdated); ts != "" {
		if t, err := time.Parse(time.RFC3339, ts); err == nil {
			due = t.Add(subAutoInterval(sub)).Unix()
			if due < 1 {
				due = 1
			}
		}
	}
	if entry.NextAttempt > due {
		due = entry.NextAttempt
	}
	return due
}

// subAutoNext returns the earliest due epoch across auto subscriptions, or 0
// when there is nothing to schedule. This is the value written to
// data/sub-auto-update.next for the shell watch's cheap gate.
func subAutoNext(meta *Meta, st *SubAutoState) int64 {
	var next int64
	if meta == nil || st == nil {
		return 0
	}
	for name, sub := range meta.Subscriptions {
		if sub == nil || !sub.AutoUpdate {
			continue
		}
		due := subAutoDueAt(sub, st.Subscriptions[name])
		if next == 0 || due < next {
			next = due
		}
	}
	return next
}

func writeSubAutoNext(p paths.Paths, next int64) error {
	if err := os.MkdirAll(filepath.Dir(p.SubAutoUpdateNext()), 0o755); err != nil {
		return err
	}
	return fsx.AtomicWriteFile(p.SubAutoUpdateNext(), []byte(strconv.FormatInt(next, 10)+"\n"), 0o600)
}

// refreshSubAutoNextLocked rewrites data/sub-auto-update.next from the current
// meta + backoff state. Callers must hold the CLI lock.
func refreshSubAutoNextLocked(p paths.Paths) error {
	meta, err := LoadMeta(p)
	if err != nil {
		return err
	}
	st, _, err := LoadSubAutoState(p)
	if err != nil {
		return err
	}
	return writeSubAutoNext(p, subAutoNext(meta, st))
}

// refreshSubAutoNextQuiet is used from add/edit/remove after their meta commit
// has already succeeded; a best-effort miss self-heals on the next watch tick
// (missing next triggers `sub update --if-due` once).
func refreshSubAutoNextQuiet(p paths.Paths) {
	if err := refreshSubAutoNextLocked(p); err != nil {
		opLog(p, "sub-auto-update", "next_refresh_failed error=%s", redact.String(err.Error()))
	}
}

func subAutoBackoff(failCount int) time.Duration {
	if failCount < 1 {
		failCount = 1
	}
	idx := failCount - 1
	if idx >= len(SubAutoBackoffHours) {
		idx = len(SubAutoBackoffHours) - 1
	}
	return time.Duration(SubAutoBackoffHours[idx]) * time.Hour
}

// subAutoErrorCategory reduces an update error to a stable, URL-free category
// for auto-update logs/state. Detail belongs in the existing redacted
// [subscription] log line and subscriptions/meta.json.
func subAutoErrorCategory(errText string) string {
	l := strings.ToLower(errText)
	switch {
	case strings.Contains(l, "deadline exceeded"), strings.Contains(l, "timeout"), strings.Contains(l, "timed out"):
		return "timeout"
	case strings.Contains(l, "x509"), strings.Contains(l, "tls"), strings.Contains(l, "certificate"):
		return "tls"
	case strings.Contains(l, "no such host"), strings.Contains(l, "server misbehaving"),
		strings.Contains(l, "resolve"), strings.Contains(l, "dns"):
		return "dns"
	case strings.Contains(l, "connection refused"), strings.Contains(l, "network is unreachable"),
		strings.Contains(l, "no route to host"), strings.Contains(l, "connect:"):
		return "connect"
	case strings.Contains(l, "returned http "), strings.Contains(l, "status code"):
		return "http_status"
	case strings.Contains(l, "yaml"), strings.Contains(l, "parse"), strings.Contains(l, "invalid subscription"),
		strings.Contains(l, "validation"):
		return "invalid_content"
	default:
		return "other"
	}
}

// clearSubAutoBackoffLocked records a successful update (manual or automatic),
// clears the failure backoff for that subscription and recomputes the next
// epoch. Callers must hold the CLI lock.
func clearSubAutoBackoffLocked(p paths.Paths, name string, now time.Time) error {
	st, exists, err := LoadSubAutoState(p)
	if err != nil {
		return err
	}
	if !exists {
		st = &SubAutoState{Schema: SubAutoStateSchema, Subscriptions: map[string]SubAutoEntry{}}
	}
	nowISO := now.UTC().Format(time.RFC3339)
	e := st.Subscriptions[name]
	e.FailCount = 0
	e.NextAttempt = 0
	e.LastError = ""
	e.LastErrorCategory = ""
	e.LastSuccess = nowISO
	st.Subscriptions[name] = e
	if err := saveSubAutoState(p, st); err != nil {
		return err
	}
	return refreshSubAutoNextLocked(p)
}

// recordSubAutoFailureLocked adds one failure to the backoff ladder and
// advances the next watch epoch. Callers must hold the CLI lock.
func recordSubAutoFailureLocked(p paths.Paths, name string, now time.Time, errText string) error {
	st, exists, err := LoadSubAutoState(p)
	if err != nil {
		return err
	}
	if !exists {
		st = &SubAutoState{Schema: SubAutoStateSchema, Subscriptions: map[string]SubAutoEntry{}}
	}
	e := st.Subscriptions[name]
	e.FailCount++
	e.LastAttempt = now.UTC().Format(time.RFC3339)
	e.NextAttempt = now.Add(subAutoBackoff(e.FailCount)).Unix()
	e.LastErrorCategory = subAutoErrorCategory(errText)
	msg := redact.String(errText)
	if len(msg) > 512 {
		msg = msg[:512]
	}
	e.LastError = msg
	st.Subscriptions[name] = e
	if err := saveSubAutoState(p, st); err != nil {
		return err
	}
	return refreshSubAutoNextLocked(p)
}

// moveSubAutoEntryLocked migrates/removes a backoff entry after a rename or
// removal. Callers must hold the CLI lock.
func moveSubAutoEntryLocked(p paths.Paths, from, to string) error {
	st, exists, err := LoadSubAutoState(p)
	if err != nil || !exists {
		return err
	}
	e, ok := st.Subscriptions[from]
	if !ok {
		return nil
	}
	delete(st.Subscriptions, from)
	if to != "" {
		st.Subscriptions[to] = e
	}
	return saveSubAutoState(p, st)
}

func dueSubNames(meta *Meta, st *SubAutoState, now time.Time) []string {
	names := make([]string, 0)
	if meta == nil || st == nil {
		return names
	}
	for name, sub := range meta.Subscriptions {
		if sub == nil || !sub.AutoUpdate {
			continue
		}
		if subAutoDueAt(sub, st.Subscriptions[name]) <= now.Unix() {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func subAutoOutcomeNext(out *SubAutoDueOutcome, p paths.Paths) {
	meta, err := LoadMeta(p)
	if err != nil {
		return
	}
	st, _, err := LoadSubAutoState(p)
	if err != nil {
		return
	}
	out.NextAttemptEpoch = subAutoNext(meta, st)
	if out.NextAttemptEpoch > 1 {
		out.NextAttempt = time.Unix(out.NextAttemptEpoch, 0).UTC().Format(time.RFC3339)
	}
}

// UpdateDue is the `sub update --if-due` entry used by `service.sh
// --rules-watch`. It only runs while the core is running and not marked
// stopped. UpdateOne is the exact manual path: it prepares outside the CLI
// lock and commits under the shared CLI lock, so manual and automatic
// refreshes cannot write the same provider/meta concurrently.
func UpdateDue(p paths.Paths) (*SubAutoDueOutcome, error) {
	return updateSubDue(p, subAutoNow().UTC())
}

func updateSubDue(p paths.Paths, now time.Time) (*SubAutoDueOutcome, error) {
	meta, err := LoadMeta(p)
	if err != nil {
		return nil, err
	}
	st, _, err := LoadSubAutoState(p)
	if err != nil {
		return nil, err
	}
	due := dueSubNames(meta, st, now)
	if len(due) == 0 {
		// Heal a missing/stale next file so the shell gate can go quiet again.
		_ = withLock(p, func() error { return refreshSubAutoNextLocked(p) })
		out := &SubAutoDueOutcome{OK: true, Skipped: "not_due"}
		subAutoOutcomeNext(out, p)
		return out, nil
	}
	if running, _ := proc.IsRunning(p); !running || fsx.Exists(p.StoppedMarker()) {
		out := &SubAutoDueOutcome{OK: true, Skipped: "core_stopped"}
		subAutoOutcomeNext(out, p)
		return out, nil
	}
	autoLock, aerr := fsx.TryAcquireLock(p.SubAutoLock(), subAutoLockStale)
	if aerr != nil {
		return nil, errs.Wrap(errs.CodeInternal, aerr, "acquire subscription auto-update lock")
	}
	if autoLock == nil {
		out := &SubAutoDueOutcome{OK: true, Skipped: "busy"}
		subAutoOutcomeNext(out, p)
		return out, nil
	}
	defer autoLock.Release()

	// Another path (manual update/edit) may have changed the schedule while we
	// were acquiring the auto-only lock; re-read before doing network work.
	meta, err = LoadMeta(p)
	if err != nil {
		return nil, err
	}
	st, _, err = LoadSubAutoState(p)
	if err != nil {
		return nil, err
	}
	due = dueSubNames(meta, st, now)
	if len(due) == 0 {
		out := &SubAutoDueOutcome{OK: true, Skipped: "not_due"}
		subAutoOutcomeNext(out, p)
		return out, nil
	}

	out := &SubAutoDueOutcome{OK: true}
	for _, name := range due {
		if running, _ := proc.IsRunning(p); !running || fsx.Exists(p.StoppedMarker()) {
			out.Skipped = "core_stopped"
			break
		}
		start := time.Now()
		res, uerr := UpdateOne(p, name, "")
		elapsed := time.Since(start).Milliseconds()
		if res == nil {
			msg := "update failed"
			if uerr != nil {
				msg = uerr.Error()
			}
			res = &UpdateResult{Name: name, OK: false, Error: redact.String(msg)}
		}
		out.Results = append(out.Results, res)
		mode := res.LastUpdateMode
		if res.OK {
			out.Succeeded++
			opLog(p, "sub-auto-update", "name=%q ok=true mode=%s duration_ms=%d", name, mode, elapsed)
			continue
		}
		out.Failed++
		out.OK = false
		msg := res.Error
		if msg == "" && uerr != nil {
			msg = uerr.Error()
		}
		category := subAutoErrorCategory(msg)
		if werr := withLock(p, func() error {
			return recordSubAutoFailureLocked(p, name, now, msg)
		}); werr != nil {
			// Do not let a bookkeeping error hide the update result; the
			// missing/stale next file will be healed on the next watch tick.
			opLog(p, "sub-auto-update", "name=%q ok=false mode=%s duration_ms=%d error_category=%s state_write_failed=%t", name, mode, elapsed, category, true)
			continue
		}
		opLog(p, "sub-auto-update", "name=%q ok=false mode=%s duration_ms=%d error_category=%s", name, mode, elapsed, category)
	}
	subAutoOutcomeNext(out, p)
	return out, nil
}

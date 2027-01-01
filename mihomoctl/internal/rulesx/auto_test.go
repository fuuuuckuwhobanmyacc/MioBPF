package rulesx

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"mihomoctl/internal/fsx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
)

func writeRuleSources(t *testing.T, p paths.Paths, sources map[string]string) {
	t.Helper()
	sf := SourcesFile{Schema: 1, Sources: map[string]Source{}}
	for name, url := range sources {
		sf.Sources[name] = Source{URL: url}
	}
	data, err := json.Marshal(sf)
	if err != nil {
		t.Fatalf("marshal sources: %v", err)
	}
	if err := os.WriteFile(p.RulesSources(), data, 0o600); err != nil {
		t.Fatalf("write rules/sources.json: %v", err)
	}
}

// writeRuleFile stages fixture bytes behind an httptest server and returns
// its URL. Local file:// sources are allowlisted to user storage dirs (#011),
// so test sources use the HTTP surface (same pattern as lock_test.go).
func writeRuleFile(t *testing.T, p paths.Paths, name string, data []byte) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/" + name + ".mrs"
}

var businessRuleNames = []string{"openai", "anthropic", "google-gemini", "youtube", "github", "google", "netflix", "disney", "hulu", "hbo", "primevideo", "telegram", "telegram-ip"}

// seedBusinessRules stages the business rule-sets as unchanged fixtures and
// returns their source entries pointing at one staged file with same bytes.
func seedBusinessRules(t *testing.T, p paths.Paths, data []byte) map[string]string {
	t.Helper()
	url := writeRuleFile(t, p, "src_business", data)
	out := map[string]string{}
	for _, name := range businessRuleNames {
		seedRule(t, p, name, data)
		out[name] = url
	}
	return out
}

func seedRule(t *testing.T, p paths.Paths, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(p.RuleFile(name), data, 0o600); err != nil {
		t.Fatalf("write existing rule: %v", err)
	}
}

func seedAutoState(t *testing.T, p paths.Paths, next int64) {
	t.Helper()
	if err := SaveAutoState(p, &AutoState{Schema: AutoUpdateSchema, NextAttempt: next, Rules: map[string]RuleAutoState{}}); err != nil {
		t.Fatalf("seed auto state: %v", err)
	}
}

func readAutoState(t *testing.T, p paths.Paths) *AutoState {
	t.Helper()
	st, exists, err := LoadAutoState(p)
	if err != nil || !exists {
		t.Fatalf("load state: exists=%v err=%v", exists, err)
	}
	return st
}

func autoTestOps() (runtimeOps, *int) {
	reloaded := 0
	ops := runtimeOps{
		running:        func(paths.Paths) (bool, int) { return true, 1234 },
		reachable:      func(paths.Paths) bool { return true },
		stopped:        func(paths.Paths) bool { return false },
		bypassRuleSets: func(paths.Paths) (map[string]bool, error) { return map[string]bool{"cn_ip": true}, nil },
		hotReload: func(paths.Paths, string) error {
			reloaded++
			return nil
		},
	}
	return ops, &reloaded
}

func resultByName(t *testing.T, out *DueOutcome, name string) *UpdateResult {
	t.Helper()
	for _, r := range out.Results {
		if r.Name == name {
			return r
		}
	}
	t.Fatalf("result %q not found in %+v", name, out.Results)
	return nil
}

func TestApplyUnchangedSkipsWriteAndRestart(t *testing.T) {
	oldBytes := fakeMRS(0x61)
	p, src := stageRuleUpdate(t, "cn_ip", oldBytes, oldBytes)
	if err := os.Remove(p.RuleFile("cn_ip") + ".bak"); err != nil && !os.IsNotExist(err) {
		t.Fatalf("remove pre-existing bak: %v", err)
	}
	// The staged source serves identical bytes over HTTP; seed the target
	// with the same content so the unchanged-bytes short-circuit applies.
	seedRule(t, p, "cn_ip", oldBytes)
	ops, reloaded := autoTestOps()
	res, err := updateOne(p, "cn_ip", src, "", ops)
	if err != nil {
		t.Fatalf("updateOne: %v", err)
	}
	if !res.OK || !res.Unchanged || res.Restarted || res.HotReloaded {
		t.Fatalf("unexpected result: %+v", res)
	}
	if *reloaded != 0 {
		t.Fatalf("reload=%d, want 0", *reloaded)
	}
	if fsx.Exists(p.RuleFile("cn_ip") + ".bak") {
		t.Fatalf("unchanged update must not create a backup")
	}
}

func TestUpdateDueBaselineNotDueAndSuccess(t *testing.T) {
	p := ruleTestPaths(t)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	prevNow := autoNow
	autoNow = func() time.Time { return now }
	defer func() { autoNow = prevNow }()
	ops, reloaded := autoTestOps()

	out, err := updateDue(p, now, ops)
	if err != nil {
		t.Fatalf("baseline updateDue: %v", err)
	}
	if out.Skipped != "baseline" || !out.OK {
		t.Fatalf("fresh updateDue = %+v, want skipped=baseline", out)
	}
	st := readAutoState(t, p)
	if st.NextAttempt != now.Add(24*time.Hour).Unix() {
		t.Fatalf("baseline next=%d, want now+24h", st.NextAttempt)
	}
	if got := strings.TrimSpace(string(readFile(t, p.RulesAutoUpdateNext()))); got != fmtInt(st.NextAttempt) {
		t.Fatalf("next file = %q, want %d", got, st.NextAttempt)
	}

	out, err = updateDue(p, now.Add(time.Hour), ops)
	if err != nil {
		t.Fatalf("not due updateDue: %v", err)
	}
	if out.Skipped != "not_due" {
		t.Fatalf("within 24h updateDue = %+v, want skipped=not_due", out)
	}

	oldIP, newIP := fakeMRS(0x71), fakeMRS(0x72)
	oldDomain, newDomain := fakeMRS(0x81), fakeMRS(0x82)
	seedRule(t, p, "cn_ip", oldIP)
	seedRule(t, p, "cn_domain", oldDomain)
	sources := seedBusinessRules(t, p, fakeMRS(0x91))
	sources["cn_ip"] = writeRuleFile(t, p, "src_ip", newIP)
	sources["cn_domain"] = writeRuleFile(t, p, "src_domain", newDomain)
	writeRuleSources(t, p, sources)

	dueAt := now.Add(24 * time.Hour)
	out, err = updateDue(p, dueAt, ops)
	if err != nil {
		t.Fatalf("due updateDue: %v", err)
	}
	if !out.OK || out.Skipped != "" || len(out.Results) != 15 {
		t.Fatalf("due outcome = %+v", out)
	}
	if *reloaded != 2 {
		t.Fatalf("reload=%d, want 2 (only changed cn_ip + cn_domain hot reload)", *reloaded)
	}
	if ip := resultByName(t, out, "cn_ip"); !ip.HotReloaded || !ip.ProviderUpdated || ip.BPFSync != BPFSyncAsync || ip.Restarted || !ip.OK {
		t.Fatalf("cn_ip result must be hot provider update with async bpf sync: %+v", ip)
	}
	if domain := resultByName(t, out, "cn_domain"); !domain.HotReloaded || !domain.ProviderUpdated || domain.BPFSync != "" || domain.Restarted || !domain.OK {
		t.Fatalf("cn_domain result must be hot provider update without bpf sync tag: %+v", domain)
	}
	st = readAutoState(t, p)
	if st.LastUpdated != isoTime(dueAt) || st.NextAttempt != dueAt.Add(24*time.Hour).Unix() || st.FailCount != 0 {
		t.Fatalf("state after success: %+v", st)
	}
	if got := readFile(t, p.RuleFile("cn_ip")); string(got) != string(newIP) {
		t.Fatalf("cn_ip not updated")
	}
	if got := readFile(t, p.RuleFile("cn_domain")); string(got) != string(newDomain) {
		t.Fatalf("cn_domain not updated")
	}
	if got := strings.TrimSpace(string(readFile(t, p.RulesAutoUpdateNext()))); got != fmtInt(dueAt.Add(24*time.Hour).Unix()) {
		t.Fatalf("next file = %q", got)
	}
}

func TestUpdateDueUnchangedEverywhereNoRestart(t *testing.T) {
	p := ruleTestPaths(t)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	ip, domain := fakeMRS(0x11), fakeMRS(0x21)
	seedRule(t, p, "cn_ip", ip)
	seedRule(t, p, "cn_domain", domain)
	sources := seedBusinessRules(t, p, fakeMRS(0x31))
	sources["cn_ip"] = writeRuleFile(t, p, "same_ip", ip)
	sources["cn_domain"] = writeRuleFile(t, p, "same_domain", domain)
	writeRuleSources(t, p, sources)
	seedAutoState(t, p, now.Add(-time.Minute).Unix())
	ops, reloaded := autoTestOps()
	out, err := updateDue(p, now, ops)
	if err != nil {
		t.Fatalf("updateDue: %v", err)
	}
	if !out.OK || out.Skipped != "" || *reloaded != 0 {
		t.Fatalf("out=%+v reload=%d", out, *reloaded)
	}
	for _, r := range out.Results {
		if !r.OK || !r.Unchanged {
			t.Fatalf("result should be unchanged: %+v", r)
		}
	}
	if fsx.Exists(p.RuleFile("cn_ip")+".bak") || fsx.Exists(p.RuleFile("cn_domain")+".bak") {
		t.Fatalf("unchanged update created .bak files")
	}
	st := readAutoState(t, p)
	if st.LastUpdated != isoTime(now) || st.NextAttempt != now.Add(24*time.Hour).Unix() {
		t.Fatalf("state = %+v", st)
	}
}

func TestUpdateDueBackoffLadderAndCap(t *testing.T) {
	p := ruleTestPaths(t)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	old := fakeMRS(0x31)
	seedRule(t, p, "cn_ip", old)
	invalid := writeRuleFile(t, p, "bad_ip", []byte("<html>bad</html>"))
	valid := writeRuleFile(t, p, "ok_domain", fakeMRS(0x41))
	writeRuleSources(t, p, map[string]string{"cn_ip": invalid, "cn_domain": valid})
	seedAutoState(t, p, now.Add(-time.Minute).Unix())
	ops, _ := autoTestOps()

	wantHours := []int{1, 2, 4, 6, 6}
	cur := now
	for i, hours := range wantHours {
		out, err := updateDue(p, cur, ops)
		if err != nil {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
		if out.OK {
			t.Fatalf("attempt %d should fail: %+v", i+1, out)
		}
		st := readAutoState(t, p)
		if st.FailCount != i+1 {
			t.Fatalf("attempt %d fail_count=%d", i+1, st.FailCount)
		}
		wantNext := cur.Add(time.Duration(hours) * time.Hour).Unix()
		if st.NextAttempt != wantNext {
			t.Fatalf("attempt %d next=%d want=%d (+%dh)", i+1, st.NextAttempt, wantNext, hours)
		}
		// Before the backoff expires nothing runs.
		out, err = updateDue(p, cur.Add(time.Duration(hours)*time.Hour-time.Second), ops)
		if err != nil {
			t.Fatalf("early check: %v", err)
		}
		if out.Skipped != "not_due" {
			t.Fatalf("early check skipped=%q, want not_due", out.Skipped)
		}
		cur = cur.Add(time.Duration(hours) * time.Hour)
	}
	if got := readFile(t, p.RuleFile("cn_ip")); string(got) != string(old) {
		t.Fatalf("old cn_ip must stay intact after failed validation")
	}
}

func TestUpdateDueSkipsWhenCoreNotRunningOrStopped(t *testing.T) {
	p := ruleTestPaths(t)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	seedAutoState(t, p, now.Add(-time.Minute).Unix())
	ops, reloaded := autoTestOps()
	ops.running = func(paths.Paths) (bool, int) { return false, 0 }
	out, err := updateDue(p, now, ops)
	if err != nil || out.Skipped != "core_stopped" {
		t.Fatalf("not running: out=%+v err=%v", out, err)
	}

	p2 := ruleTestPaths(t)
	seedAutoState(t, p2, now.Add(-time.Minute).Unix())
	ops2, reloaded2 := autoTestOps()
	ops2.stopped = func(paths.Paths) bool { return true }
	out, err = updateDue(p2, now, ops2)
	if err != nil || out.Skipped != "core_stopped" {
		t.Fatalf("stopped marker: out=%+v err=%v", out, err)
	}
	if *reloaded+*reloaded2 != 0 {
		t.Fatalf("skipped runs must not reload")
	}
	st := readAutoState(t, p)
	if st.FailCount != 0 || st.LastUpdated != "" || st.NextAttempt != now.Add(-time.Minute).Unix() {
		t.Fatalf("skip must not modify state/backoff: %+v", st)
	}
}

func TestUpdateDueSkipsWhenUnreachable(t *testing.T) {
	p := ruleTestPaths(t)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	seedAutoState(t, p, now.Add(-time.Minute).Unix())
	ops, _ := autoTestOps()
	ops.reachable = func(paths.Paths) bool { return false }
	out, err := updateDue(p, now, ops)
	if err != nil || out.Skipped != "core_unreachable" {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if st := readAutoState(t, p); st.FailCount != 0 {
		t.Fatalf("unreachable skip must not backoff: %+v", st)
	}
}

func TestUpdateDueSkipsWhenGlobalLockBusy(t *testing.T) {
	p := ruleTestPaths(t)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	old := fakeMRS(0x51)
	seedRule(t, p, "cn_ip", old)
	seedRule(t, p, "cn_domain", fakeMRS(0x61))
	writeRuleSources(t, p, map[string]string{
		"cn_ip":     writeRuleFile(t, p, "new_ip", fakeMRS(0x52)),
		"cn_domain": writeRuleFile(t, p, "new_domain", fakeMRS(0x62)),
	})
	seedAutoState(t, p, now.Add(-time.Minute).Unix())
	lock, err := fsx.AcquireLock(p.LockFile())
	if err != nil || lock == nil {
		t.Fatalf("pre-acquire global lock: %v", err)
	}
	defer lock.Release()
	ops, reloaded := autoTestOps()
	out, err := updateDue(p, now, ops)
	if err != nil || out.Skipped != "busy" {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if *reloaded != 0 {
		t.Fatalf("busy skip must not reload")
	}
	if got := readFile(t, p.RuleFile("cn_ip")); string(got) != string(old) {
		t.Fatalf("busy skip must not write files")
	}
	if st := readAutoState(t, p); st.FailCount != 0 || st.NextAttempt != now.Add(-time.Minute).Unix() {
		t.Fatalf("busy skip must not modify state: %+v", st)
	}
}

func TestUpdateDueSkipsWhenAutoLockBusy(t *testing.T) {
	p := ruleTestPaths(t)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	seedAutoState(t, p, now.Add(-time.Minute).Unix())
	autoLock, err := fsx.TryAcquireLock(p.RulesAutoLock(), time.Minute)
	if err != nil || autoLock == nil {
		t.Fatalf("pre-acquire auto lock: lock=%v err=%v", autoLock, err)
	}
	defer autoLock.Release()
	ops, _ := autoTestOps()
	out, err := updateDue(p, now, ops)
	if err != nil || out.Skipped != "busy" {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestUpdateDueStopDuringFetchSkipsWithoutStateChange(t *testing.T) {
	p := ruleTestPaths(t)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	old := fakeMRS(0x71)
	seedRule(t, p, "cn_ip", old)
	seedRule(t, p, "cn_domain", fakeMRS(0x81))
	writeRuleSources(t, p, map[string]string{
		"cn_ip":     writeRuleFile(t, p, "new_ip", fakeMRS(0x72)),
		"cn_domain": writeRuleFile(t, p, "new_domain", fakeMRS(0x82)),
	})
	seedAutoState(t, p, now.Add(-time.Minute).Unix())
	ops, reloaded := autoTestOps()
	calls := 0
	ops.stopped = func(paths.Paths) bool {
		calls++
		return calls > 1 // simulate user stop during download
	}
	out, err := updateDue(p, now, ops)
	if err != nil || out.Skipped != "core_stopped" {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if *reloaded != 0 {
		t.Fatalf("stop during fetch must not apply: reload=%d", *reloaded)
	}
	if got := readFile(t, p.RuleFile("cn_ip")); string(got) != string(old) {
		t.Fatalf("stop during fetch must not overwrite rule file")
	}
	if st := readAutoState(t, p); st.FailCount != 0 || st.LastUpdated != "" || st.NextAttempt != now.Add(-time.Minute).Unix() {
		t.Fatalf("stop during fetch must not change state: %+v", st)
	}
}

func TestUpdateDueStopBeforeHotReloadRollsBackAndSkips(t *testing.T) {
	p := ruleTestPaths(t)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	old := fakeMRS(0x91)
	seedRule(t, p, "cn_ip", old)
	seedRule(t, p, "cn_domain", fakeMRS(0xa1))
	writeRuleSources(t, p, map[string]string{
		"cn_ip":     writeRuleFile(t, p, "new_ip", fakeMRS(0x92)),
		"cn_domain": writeRuleFile(t, p, "new_domain", fakeMRS(0xa2)),
	})
	seedAutoState(t, p, now.Add(-time.Minute).Unix())
	ops, _ := autoTestOps()
	ops.hotReload = func(paths.Paths, string) error { return proc.ErrStoppedByUser }
	out, err := updateDue(p, now, ops)
	if err != nil || out.Skipped != "core_stopped" {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if got := readFile(t, p.RuleFile("cn_ip")); string(got) != string(old) {
		t.Fatalf("cn_ip must stay unchanged after guarded reload refusal")
	}
	if st := readAutoState(t, p); st.FailCount != 0 || st.LastUpdated != "" || st.NextAttempt != now.Add(-time.Minute).Unix() {
		t.Fatalf("stop guard must not change state/backoff: %+v", st)
	}
}

func TestUpdateDueStopDuringHotReloadRollsBackAndSkips(t *testing.T) {
	p := ruleTestPaths(t)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	old := fakeMRS(0xb1)
	seedRule(t, p, "cn_ip", fakeMRS(0xc1))
	seedRule(t, p, "cn_domain", old)
	writeRuleSources(t, p, map[string]string{
		"cn_ip":     writeRuleFile(t, p, "new_ip", fakeMRS(0xc1)),
		"cn_domain": writeRuleFile(t, p, "new_domain", fakeMRS(0xb2)),
	})
	seedAutoState(t, p, now.Add(-time.Minute).Unix())
	ops, _ := autoTestOps()
	ops.hotReload = func(paths.Paths, string) error { return errors.New("core down during reload") }
	stopped := false
	ops.stopped = func(paths.Paths) bool { return stopped }
	ops.bypassRuleSets = func(paths.Paths) (map[string]bool, error) {
		return map[string]bool{"cn_ip": true}, nil
	}
	// Make stopped() true once the hot reload error is being classified.
	ops.hotReload = func(paths.Paths, string) error {
		stopped = true
		return errors.New("core down during reload")
	}
	out, err := updateDue(p, now, ops)
	if err != nil || out.Skipped != "core_stopped" {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if got := readFile(t, p.RuleFile("cn_domain")); string(got) != string(old) {
		t.Fatalf("cn_domain must be rolled back after stop during reload")
	}
	if st := readAutoState(t, p); st.FailCount != 0 {
		t.Fatalf("stop during reload must not backoff: %+v", st)
	}
}

func TestAutoConfigDefaultsOnAndToggle(t *testing.T) {
	p := ruleTestPaths(t)
	enabled, persisted, err := ReadAutoUpdateEnabled(p)
	if err != nil || !enabled || persisted {
		t.Fatalf("missing conf = enabled:%v persisted:%v err:%v", enabled, persisted, err)
	}
	changed, err := SetAutoUpdateEnabled(p, false)
	if err != nil || !changed {
		t.Fatalf("disable: changed=%v err=%v", changed, err)
	}
	if got := strings.TrimSpace(string(readFile(t, p.RulesAutoUpdateConf()))); got != "off" {
		t.Fatalf("conf=%q want off", got)
	}
	if enabled, persisted, err := ReadAutoUpdateEnabled(p); err != nil || enabled || !persisted {
		t.Fatalf("after off = %v/%v/%v", enabled, persisted, err)
	}
	// Enabling without state creates the 24h baseline.
	before := time.Now()
	changed, err = SetAutoUpdateEnabled(p, true)
	if err != nil || !changed {
		t.Fatalf("enable: changed=%v err=%v", changed, err)
	}
	st := readAutoState(t, p)
	if st.NextAttempt < before.Add(24*time.Hour).Unix()-2 || st.NextAttempt > time.Now().Add(24*time.Hour).Unix()+2 {
		t.Fatalf("baseline next=%d not ~now+24h", st.NextAttempt)
	}
	// Existing state is preserved by EnsureAutoBaseline.
	st.NextAttempt = 12345
	if err := SaveAutoState(p, st); err != nil {
		t.Fatalf("save state: %v", err)
	}
	if created, err := EnsureAutoBaseline(p); err != nil || created {
		t.Fatalf("EnsureAutoBaseline on existing = %v/%v", created, err)
	}
	if got := readAutoState(t, p); got.NextAttempt != 12345 {
		t.Fatalf("baseline overwrote existing state: %+v", got)
	}
}

func TestUpdateDueFailsWhenCoreStopsDuringHotReloadStatus(t *testing.T) {
	// Retrieving bypass metadata failure is treated as a backed-off failure.
	p := ruleTestPaths(t)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	seedAutoState(t, p, now.Add(-time.Minute).Unix())
	ops, _ := autoTestOps()
	ops.bypassRuleSets = func(paths.Paths) (map[string]bool, error) { return nil, errors.New("no bypass config") }
	out, err := updateDue(p, now, ops)
	if err != nil || out.OK || out.FailCount != 1 {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if got := out.NextAttempt; got != isoTime(now.Add(time.Hour)) {
		t.Fatalf("next=%q want %q", got, isoTime(now.Add(time.Hour)))
	}
}

func fmtInt(v int64) string {
	return strconv.FormatInt(v, 10)
}

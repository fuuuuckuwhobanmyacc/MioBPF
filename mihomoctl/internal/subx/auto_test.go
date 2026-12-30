package subx

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
)

// copyDefaultFragments gives a test data dir the five required config
// fragments (plus app-policy.conf) so configx.BuildFast can actually run.
func copyDefaultFragments(t *testing.T, p paths.Paths, controllerHost string) {
	t.Helper()
	// Host-side tests cannot run Android's pm/cmd; provide the same fixture
	// overrides the apppolicy tests use for user ids and role/service lookups.
	dir := t.TempDir()
	t.Setenv("MIHOMO_USER_IDS", "0")
	t.Setenv("MIHOMO_SAFETY_DIR", dir)
	t.Setenv("MIHOMO_PM_DIR", dir)
	defaults := filepath.Join("..", "..", "..", "module", "defaults")
	for _, name := range []string{"base.yaml", "inbound.yaml", "dns.yaml", "proxy-groups.yaml", "rules.yaml", "app-policy.conf"} {
		data, err := os.ReadFile(filepath.Join(defaults, name))
		if err != nil {
			t.Fatalf("read default %s: %v", name, err)
		}
		if name == "base.yaml" && controllerHost != "" {
			data = []byte(strings.Replace(string(data), "external-controller: 127.0.0.1:9090", "external-controller: "+controllerHost, 1))
		}
		if name == "app-policy.conf" {
			// The production default has telephony bypass rows that resolve
			// Android package UIDs through `pm`; this host-side test has no pm.
			data = []byte("# app-policy-mode: off\n")
		}
		if err := os.WriteFile(p.ConfigFragment(name), data, 0o600); err != nil {
			t.Fatalf("write test fragment %s: %v", name, err)
		}
	}
}

func seedSubAutoMeta(t *testing.T, p paths.Paths, name, subURL string, auto bool, intervalHours int, lastUpdated time.Time) {
	t.Helper()
	meta := &Meta{Schema: MetaSchema, Subscriptions: map[string]*Sub{
		name: {
			Name: name, SourceType: SourceRemote, URL: subURL,
			UpdateMode: UpdateModeDirect, LastUpdateMode: UpdateModeDirect,
			AutoUpdate: auto, UpdateIntervalHours: intervalHours,
			LastUpdated: lastUpdated.UTC().Format(time.RFC3339), LastStatus: "ok", NodeCount: 1,
		},
	}}
	if err := SaveMeta(p, meta); err != nil {
		t.Fatalf("save meta: %v", err)
	}
}

func readNextFile(t *testing.T, p paths.Paths) int64 {
	t.Helper()
	data, err := os.ReadFile(p.SubAutoUpdateNext())
	if err != nil {
		t.Fatalf("read next: %v", err)
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
	if err != nil {
		t.Fatalf("parse next %q: %v", data, err)
	}
	return n
}

func autoSuccessController(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	t.Cleanup(srv.Close)
	return srv
}

func controllerHostOf(t *testing.T, raw string) string {
	t.Helper()
	return strings.TrimPrefix(strings.TrimPrefix(raw, "http://"), "https://")
}

func withFakeCore(t *testing.T, p paths.Paths) paths.Paths {
	t.Helper()
	// Tests write their own PID as the core PID; on Linux IsRunning verifies
	// /proc/<pid>/exe against CoreBin, so point it at the test binary itself.
	core, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	p.CoreBin = core
	return p
}

func TestSubAutoDueAtAndNextUsesPerSubscriptionInterval(t *testing.T) {
	updatedA := time.Date(2026, 12, 21, 20, 35, 54, 0, time.UTC) // 吹雪云: +12h = 16:35:54 CST
	updatedB := time.Date(2026, 12, 21, 14, 17, 40, 0, time.UTC) // 免流云: +24h = 22:17:40 CST
	meta := &Meta{Subscriptions: map[string]*Sub{
		"吹雪云": {Name: "吹雪云", AutoUpdate: true, UpdateIntervalHours: 12, LastUpdated: updatedA.Format(time.RFC3339)},
		"免流云": {Name: "免流云", AutoUpdate: true, UpdateIntervalHours: 24, LastUpdated: updatedB.Format(time.RFC3339)},
		"水牛云": {Name: "水牛云", AutoUpdate: false, UpdateIntervalHours: 1, LastUpdated: updatedB.Format(time.RFC3339)},
	}}
	st := &SubAutoState{Schema: SubAutoStateSchema, Subscriptions: map[string]SubAutoEntry{}}
	wantNext := time.Date(2026, 12, 22, 8, 35, 54, 0, time.UTC).Unix()
	if got := subAutoNext(meta, st); got != wantNext {
		t.Fatalf("subAutoNext = %d, want %d", got, wantNext)
	}
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	if got := dueSubNames(meta, st, now); len(got) != 1 || got[0] != "吹雪云" {
		t.Fatalf("dueSubNames at 09:00Z = %v, want [吹雪云]", got)
	}
	// A failure backoff later than the normal due time wins.
	st.Subscriptions["吹雪云"] = SubAutoEntry{FailCount: 1, NextAttempt: now.Unix() + 3600}
	if got := subAutoNext(meta, st); got != now.Unix()+3600 {
		t.Fatalf("backoff next = %d, want %d", got, now.Unix()+3600)
	}
	if got := dueSubNames(meta, st, now); len(got) != 0 {
		t.Fatalf("backed-off subscription must not be due: %v", got)
	}
	// A missing last_updated is immediately due; 0 is reserved for "nothing to schedule".
	meta.Subscriptions["无时间"] = &Sub{Name: "无时间", AutoUpdate: true, UpdateIntervalHours: 24}
	if got := subAutoDueAt(meta.Subscriptions["无时间"], SubAutoEntry{}); got != 1 {
		t.Fatalf("missing last_updated due = %d, want 1", got)
	}
}

func TestUpdateDueNotDueDoesNotFetchAndWritesNext(t *testing.T) {
	p := testPaths(t)
	copyDefaultFragments(t, p, "")
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		_, _ = w.Write([]byte(testSubscriptionYAML))
	}))
	defer srv.Close()
	now := time.Now().UTC()
	seedSubAutoMeta(t, p, "未到期", srv.URL, true, 12, now.Add(-time.Hour))

	out, err := updateSubDue(p, now)
	if err != nil || out == nil || !out.OK || out.Skipped != "not_due" {
		t.Fatalf("updateSubDue = %+v err=%v", out, err)
	}
	if atomic.LoadInt32(&hits) != 0 {
		t.Fatalf("not-due run fetched the subscription (%d hits)", hits)
	}
	want := now.Add(-time.Hour).Add(12 * time.Hour).Unix()
	if got := readNextFile(t, p); got != want {
		t.Fatalf("next = %d, want %d", got, want)
	}
}

func TestUpdateDueSuccessUpdatesMetaAndClearsState(t *testing.T) {
	p := testPaths(t)
	ctrl := autoSuccessController(t)
	copyDefaultFragments(t, p, controllerHostOf(t, ctrl.URL))
	p = withFakeCore(t, p)
	var hits int32
	subSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		_, _ = w.Write([]byte(testSubscriptionYAML2))
	}))
	defer subSrv.Close()

	now := time.Now().UTC().Truncate(time.Second)
	seedSubAutoMeta(t, p, "到期成功", subSrv.URL, true, 12, now.Add(-13*time.Hour))
	if err := proc.WritePID(p, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	out, err := updateSubDue(p, now)
	if err != nil || out == nil || !out.OK || out.Succeeded != 1 || out.Failed != 0 || out.Skipped != "" {
		t.Fatalf("updateSubDue = %+v err=%v", out, err)
	}
	if atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("hits = %d, want 1", hits)
	}
	meta, _ := LoadMeta(p)
	sub := meta.Subscriptions["到期成功"]
	if sub == nil || sub.LastStatus != "ok" || sub.NodeCount != 1 {
		t.Fatalf("meta after success = %+v", sub)
	}
	last, perr := time.Parse(time.RFC3339, sub.LastUpdated)
	if perr != nil || last.Before(now) {
		t.Fatalf("last_updated = %q, want at/after %v", sub.LastUpdated, now)
	}
	if got := readNextFile(t, p); got != last.Add(12*time.Hour).Unix() {
		t.Fatalf("next = %d, want %d", got, last.Add(12*time.Hour).Unix())
	}
	st, exists, _ := LoadSubAutoState(p)
	if !exists {
		t.Fatal("sub-auto-update.json not written on success")
	}
	e := st.Subscriptions["到期成功"]
	if e.FailCount != 0 || e.NextAttempt != 0 || e.LastSuccess == "" {
		t.Fatalf("auto entry after success = %+v", e)
	}
}

func TestUpdateDueFailureBacksOffThenSuccessResets(t *testing.T) {
	p := testPaths(t)
	ctrl := autoSuccessController(t)
	copyDefaultFragments(t, p, controllerHostOf(t, ctrl.URL))
	p = withFakeCore(t, p)
	now := time.Now().UTC().Truncate(time.Second)
	dead := closedLoopbackURL(t) + "/sub"
	seedSubAutoMeta(t, p, "失败退避", dead, true, 12, now.Add(-13*time.Hour))
	if err := proc.WritePID(p, os.Getpid()); err != nil {
		t.Fatal(err)
	}

	out, err := updateSubDue(p, now)
	if err != nil || out == nil || out.OK || out.Failed != 1 || out.Succeeded != 0 || len(out.Results) != 1 || out.Results[0].OK {
		t.Fatalf("failing due run = %+v err=%v", out, err)
	}
	st, _, _ := LoadSubAutoState(p)
	e := st.Subscriptions["失败退避"]
	if e.FailCount != 1 || e.NextAttempt != now.Add(time.Hour).Unix() || e.LastErrorCategory == "" {
		t.Fatalf("entry after failure = %+v", e)
	}
	if e.LastAttempt != now.Format(time.RFC3339) {
		t.Fatalf("last_attempt = %q", e.LastAttempt)
	}
	if got := readNextFile(t, p); got != e.NextAttempt {
		t.Fatalf("next = %d, want %d", got, e.NextAttempt)
	}
	if strings.Contains(e.LastError, "token=") {
		t.Fatalf("state leaked a raw URL/token: %q", e.LastError)
	}

	// Before the backoff deadline: no network work.
	out2, err := updateSubDue(p, now.Add(30*time.Minute))
	if err != nil || out2 == nil || !out2.OK || out2.Skipped != "not_due" || out2.Failed != 0 {
		t.Fatalf("backed-off run = %+v err=%v", out2, err)
	}

	// At the backoff deadline with a working source: success clears the ladder.
	var hits int32
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		_, _ = w.Write([]byte(testSubscriptionYAML2))
	}))
	defer good.Close()
	meta, _ := LoadMeta(p)
	meta.Subscriptions["失败退避"].URL = good.URL
	if err := SaveMeta(p, meta); err != nil {
		t.Fatal(err)
	}
	out3, err := updateSubDue(p, now.Add(time.Hour))
	if err != nil || out3 == nil || !out3.OK || out3.Succeeded != 1 || out3.Failed != 0 {
		t.Fatalf("retry after backoff = %+v err=%v", out3, err)
	}
	if atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("retry hits = %d, want 1", hits)
	}
	st, _, _ = LoadSubAutoState(p)
	e = st.Subscriptions["失败退避"]
	if e.FailCount != 0 || e.NextAttempt != 0 || e.LastError != "" || e.LastSuccess == "" {
		t.Fatalf("entry after success = %+v", e)
	}
}

// Regression for the manual-refresh case: a subscription that previously
// failed must not stay stuck in a backoff after the user successfully updates
// it by hand. UpdateOne must clear the entry and recompute next on its own.
func TestManualUpdateSuccessClearsBackoffAndRecomputesNext(t *testing.T) {
	p := testPaths(t)
	copyDefaultFragments(t, p, "")
	p = withFakeCore(t, p)
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		_, _ = w.Write([]byte(testSubscriptionYAML2))
	}))
	defer srv.Close()
	now := time.Now().UTC()
	seedSubAutoMeta(t, p, "手动救回", srv.URL, true, 12, now.Add(-13*time.Hour))
	st := &SubAutoState{Schema: SubAutoStateSchema, Subscriptions: map[string]SubAutoEntry{
		"手动救回": {FailCount: 3, NextAttempt: now.Add(6 * time.Hour).Unix(), LastError: "timeout", LastErrorCategory: "timeout"},
	}}
	if err := saveSubAutoState(p, st); err != nil {
		t.Fatal(err)
	}
	if err := writeSubAutoNext(p, now.Add(6*time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}

	res, err := UpdateOne(p, "手动救回", "")
	if err != nil || res == nil || !res.OK {
		t.Fatalf("manual UpdateOne = %+v err=%v", res, err)
	}
	if atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("hits = %d, want 1", hits)
	}
	st2, _, err := LoadSubAutoState(p)
	if err != nil {
		t.Fatal(err)
	}
	e := st2.Subscriptions["手动救回"]
	if e.FailCount != 0 || e.NextAttempt != 0 || e.LastError != "" || e.LastErrorCategory != "" || e.LastSuccess == "" {
		t.Fatalf("manual success did not clear backoff: %+v", e)
	}
	meta, _ := LoadMeta(p)
	last, perr := time.Parse(time.RFC3339, meta.Subscriptions["手动救回"].LastUpdated)
	if perr != nil {
		t.Fatalf("last_updated parse: %v", perr)
	}
	if got := readNextFile(t, p); got != last.Add(12*time.Hour).Unix() {
		t.Fatalf("next = %d, want %d", got, last.Add(12*time.Hour).Unix())
	}
}

func TestUpdateDueSkipsWhenCoreStopped(t *testing.T) {
	p := testPaths(t)
	copyDefaultFragments(t, p, "")
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		_, _ = w.Write([]byte(testSubscriptionYAML))
	}))
	defer srv.Close()
	now := time.Now().UTC()
	seedSubAutoMeta(t, p, "停核不跑", srv.URL, true, 12, now.Add(-13*time.Hour))
	out, err := updateSubDue(p, now)
	if err != nil || out == nil || !out.OK || out.Skipped != "core_stopped" {
		t.Fatalf("stopped run = %+v err=%v", out, err)
	}
	if atomic.LoadInt32(&hits) != 0 {
		t.Fatalf("stopped core must not fetch (hits=%d)", hits)
	}
}

func TestSubAutoErrorCategory(t *testing.T) {
	cases := map[string]string{
		`direct fetch failed: Get "https://***": context deadline exceeded`:                "timeout",
		`lookup xn--example.invalid: no such host`:                                         "dns",
		`tls: failed to verify certificate: x509: certificate signed by unknown authority`: "tls",
		`dial tcp 127.0.0.1:9: connect: connection refused`:                                "connect",
		`subscription server returned HTTP 502`:                                            "http_status",
		`invalid subscription yaml: cannot parse proxies`:                                  "invalid_content",
		`something else entirely`:                                                          "other",
	}
	for in, want := range cases {
		if got := subAutoErrorCategory(in); got != want {
			t.Errorf("category(%q) = %q, want %q", in, got, want)
		}
	}
}

var _ = fmt.Sprintf

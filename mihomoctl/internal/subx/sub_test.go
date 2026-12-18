package subx

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
	"mihomoctl/internal/configx"
	"mihomoctl/internal/nodesx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/yamlutil"
)

func TestParseUserInfo(t *testing.T) {
	ui := ParseUserInfo("upload=100; download=200; total=4096; expire=4102444800")
	if ui == nil || ui.Upload != 100 || ui.Download != 200 || ui.Total != 4096 || ui.Expire != 4102444800 {
		t.Fatalf("unexpected: %+v", ui)
	}
	if ParseUserInfo("") != nil || ParseUserInfo("garbage") != nil {
		t.Fatal("expected nil for empty/garbage")
	}
}

func TestValidateSubscription(t *testing.T) {
	good := `proxies:
  - name: "HK 01"
    type: ss
    server: 1.2.3.4
    port: 443
    cipher: aes-128-gcm
    password: x
  - name: JP
    type: vmess
    server: a.example.com
    port: 443
    uuid: 11111111-1111-1111-1111-111111111111
    cipher: auto
`
	ps, err := validateSubscription([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	if ps.NodeCount != 2 || ps.Types["HK 01"] != "ss" {
		t.Fatalf("parsed=%+v", ps)
	}
	badCases := map[string]string{
		"html":         "<html>error</html>",
		"empty":        "",
		"noproxies":    "foo: bar\n",
		"emptyproxies": "proxies: []\n",
		"dup":          "proxies:\n  - name: A\n    type: ss\n  - name: A\n    type: ss\n",
		"missingtype":  "proxies:\n  - name: A\n",
	}
	for name, body := range badCases {
		if _, err := validateSubscription([]byte(body)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestValidateName(t *testing.T) {
	for _, ok := range []string{"demo", "sub-1", "A_b.c", "x", "吹雪云", "香港 01", "机场 (2)"} {
		if err := validateName(ok); err != nil {
			t.Errorf("%q rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "../x", ".hidden", "a/b", "a\\b", "a:b", "a?b", " leading", "trailing ", "a\x01b", "very-long-" + strings.Repeat("x", 60)} {
		if err := validateName(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestAutoNameFromHeaders(t *testing.T) {
	title := "吹雪云"
	enc := base64.StdEncoding.EncodeToString([]byte(title))
	cases := []struct {
		name string
		f    fetched
		src  string
		want string
	}{
		{"profile-title-base64", fetched{profileTitle: "base64:" + enc}, "https://example.com/sub", title},
		{"profile-title-plain", fetched{profileTitle: "  Water Buffalo  "}, "https://example.com/sub", "Water Buffalo"},
		{"profile-title-unsafe", fetched{profileTitle: "A/B:C"}, "https://example.com/sub", "A B C"},
		{"content-disposition-star", fetched{disposition: `attachment; filename*=UTF-8''%E5%96%B5%E5%8D%B7.yaml`}, "https://example.com/sub", "喵卷"},
		{"content-disposition-quoted", fetched{disposition: `attachment; filename="my-airport.yaml"`}, "https://example.com/sub", "my-airport"},
		{"host-fallback", fetched{}, "https://www.airport.example:8443/sub?token=xxx", "airport.example"},
		{"local-fallback", fetched{}, "file:///tmp/MySub.yaml", "MySub"},
		{"default", fetched{}, "/tmp/.yaml", "订阅"},
	}
	for _, c := range cases {
		if got := autoName(&c.f, c.src); got != c.want {
			t.Errorf("%s: autoName=%q want %q", c.name, got, c.want)
		}
	}
	if got := decodeProfileTitle("=?UTF-8?B?" + enc + "?="); got != title {
		t.Errorf("rfc2047 decode=%q", got)
	}
}

func TestUniqueAutoName(t *testing.T) {
	meta := &Meta{Schema: 1, Subscriptions: map[string]*Sub{"机场": {}, "机场 (2)": {}}}
	if got := uniqueAutoName(meta, "机场"); got != "机场 (3)" {
		t.Errorf("got %q", got)
	}
	if got := uniqueAutoName(meta, "新机场"); got != "新机场" {
		t.Errorf("got %q", got)
	}
	long := strings.Repeat("长", 60)
	truncated := string([]rune(long)[:maxNameRunes])
	if got := uniqueAutoName(meta, long); got != truncated {
		t.Errorf("long no-collision=%q", got)
	}
	meta.Subscriptions[truncated] = &Sub{}
	got := uniqueAutoName(meta, long)
	if len([]rune(got)) > maxNameRunes || !strings.HasSuffix(got, " (2)") {
		t.Errorf("long candidate invalid: %q (%d runes)", got, len([]rune(got)))
	}
	delete(meta.Subscriptions, truncated)
}

const activeSubsGroupsFixture = `# top comment
proxy-groups:
  - name: PROXY
    type: select
    proxies:
      - SMART
      - DIRECT
    include-all: true
    include-all-providers: true
    # keep this comment
    use: [sub_a, sub_b]
    custom-field: keep-me
  - name: SMART
    type: smart
    use: [sub_a, sub_b]
    include-all: true
    include-all-providers: true
    proxies: []
    empty-fallback: REJECT
  - name: OTHER
    type: select
    use: [manual]
proxy-providers:
  sub_a:
    type: file
    path: /old/a.yaml
`

func newActiveSubsTestPaths(t *testing.T) paths.Paths {
	t.Helper()
	root := t.TempDir()
	p := paths.Paths{
		ModuleDir:  filepath.Join(root, "module"),
		DataDir:    filepath.Join(root, "data"),
		RuntimeDir: filepath.Join(root, "runtime"),
	}
	if err := p.EnsureDataDirs(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.ConfigFragment("proxy-groups.yaml"), []byte(activeSubsGroupsFixture), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"sub_a": "proxies:\n  - name: a-node\n    type: ss\n",
		"sub_b": "proxies:\n  - name: b-node\n    type: ss\n",
	} {
		if err := os.WriteFile(p.ProviderFile(name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	meta := &Meta{Schema: 1, Subscriptions: map[string]*Sub{
		"sub_a": {Name: "sub_a", Enabled: true},
		"sub_b": {Name: "sub_b", Enabled: true},
	}}
	if err := SaveMeta(p, meta); err != nil {
		t.Fatal(err)
	}
	return p
}

func inactiveActiveSubsOps(t *testing.T) (activeSubsOps, *int, *int) {
	t.Helper()
	starts, stops := 0, 0
	ops := activeSubsOps{
		running: func(paths.Paths) (bool, int) { return false, 0 },
		stop: func(paths.Paths) (*proc.StopResult, error) {
			stops++
			return nil, errors.New("stop should not be called without a running core")
		},
		start: func(paths.Paths, proc.StartOptions) (*proc.StartResult, error) {
			starts++
			return nil, errors.New("start should not be called without a running core")
		},
		build: func(paths.Paths) (*configx.BuildResult, error) {
			return &configx.BuildResult{Merged: map[string]any{}}, nil
		},
		buildFast: func(paths.Paths) (*configx.BuildResult, error) {
			return &configx.BuildResult{Merged: map[string]any{}}, nil
		},
		commit: func(paths.Paths, *configx.BuildResult) error { return nil },
	}
	return ops, &starts, &stops
}

func readGroupsNode(t *testing.T, p paths.Paths) (*yaml.Node, *yaml.Node) {
	t.Helper()
	data, err := os.ReadFile(p.ConfigFragment("proxy-groups.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := yamlutil.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	root, err := yamlutil.Root(doc)
	if err != nil {
		t.Fatal(err)
	}
	return doc, root
}

func TestPlanActiveSubsSwitchesToSingle(t *testing.T) {
	meta := &Meta{Schema: 1, Subscriptions: map[string]*Sub{
		"sub_a": {Name: "sub_a", Enabled: true},
		"sub_b": {Name: "sub_b", Enabled: false},
	}}
	desired, changed, err := planActiveSubs(meta, "sub_b")
	if err != nil || !changed || desired["sub_a"] || !desired["sub_b"] {
		t.Fatalf("use sub_b: desired=%v changed=%v err=%v", desired, changed, err)
	}
	if _, changed, err := planActiveSubs(meta, "sub_a"); err != nil || changed {
		t.Fatalf("using the sole active subscription should be a no-op: changed=%v err=%v", changed, err)
	}
	if _, _, err := planActiveSubs(meta, "missing"); err == nil {
		t.Fatal("missing subscription should fail")
	}
	multi := &Meta{Schema: 1, Subscriptions: map[string]*Sub{
		"sub_a": {Name: "sub_a", Enabled: true},
		"sub_b": {Name: "sub_b", Enabled: true},
	}}
	desired, changed, err = planActiveSubs(multi, "sub_b")
	if err != nil || !changed || desired["sub_a"] || !desired["sub_b"] {
		t.Fatalf("switching from multiple enabled must disable others: desired=%v changed=%v err=%v", desired, changed, err)
	}
}

func TestShouldEnableNewSubscription(t *testing.T) {
	if !shouldEnableNewSubscription(&Meta{Subscriptions: map[string]*Sub{}}) {
		t.Fatal("first subscription should be enabled")
	}
	if shouldEnableNewSubscription(&Meta{Subscriptions: map[string]*Sub{"sub_a": {Name: "sub_a", Enabled: true}}}) {
		t.Fatal("later subscriptions should default to disabled")
	}
}

func TestEnsureSoleSubscriptionEnabled(t *testing.T) {
	meta := &Meta{Subscriptions: map[string]*Sub{"sub_a": {Name: "sub_a", Enabled: false}}}
	if !ensureSoleSubscriptionEnabled(meta) || !meta.Subscriptions["sub_a"].Enabled {
		t.Fatalf("sole subscription should be enabled: %+v", meta.Subscriptions)
	}
	meta = &Meta{Subscriptions: map[string]*Sub{
		"sub_a": {Name: "sub_a", Enabled: false},
		"sub_b": {Name: "sub_b", Enabled: false},
	}}
	if ensureSoleSubscriptionEnabled(meta) || meta.Subscriptions["sub_a"].Enabled || meta.Subscriptions["sub_b"].Enabled {
		t.Fatalf("multiple subscriptions must not be auto-selected: %+v", meta.Subscriptions)
	}
}

func TestSyncManagedGroupUseWithoutEnabledSubscriptions(t *testing.T) {
	doc, err := yamlutil.Parse([]byte(`proxy-groups:
  - name: PROXY
    type: select
    use: [sub_a]
  - name: SMART
    type: smart
    use: [sub_a]
    proxies: []
`))
	if err != nil {
		t.Fatal(err)
	}
	root, err := yamlutil.Root(doc)
	if err != nil {
		t.Fatal(err)
	}
	if warnings := syncManagedGroupUse(root, nil); len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	for _, groupName := range []string{"PROXY", "SMART"} {
		if got := yamlutil.SeqToStr(yamlutil.MapGet(yamlutil.FindGroup(root, groupName), "use")); len(got) != 0 {
			t.Fatalf("%s use = %v, want empty", groupName, got)
		}
	}
	smart := yamlutil.FindGroup(root, "SMART")
	if got := yamlutil.SeqToStr(yamlutil.MapGet(smart, "proxies")); !reflect.DeepEqual(got, []string{"REJECT"}) {
		t.Fatalf("SMART proxies = %v, want [REJECT]", got)
	}
}

func TestApplyActiveSubsRetainsDefinitionsAndStripsIncludeAll(t *testing.T) {
	p := newActiveSubsTestPaths(t)
	ops, starts, stops := inactiveActiveSubsOps(t)
	op, err := applyActiveSubsWithOps(p, "sub_a", ops)
	if err != nil {
		t.Fatalf("Use sub_a: %v", err)
	}
	if op.Restarted || *starts != 0 || *stops != 0 {
		t.Fatalf("stopped core should not be restarted: op=%+v starts=%d stops=%d", op, *starts, *stops)
	}
	meta, err := LoadMeta(p)
	if err != nil {
		t.Fatal(err)
	}
	if !meta.Subscriptions["sub_a"].Enabled || meta.Subscriptions["sub_b"].Enabled {
		t.Fatalf("enabled flags wrong after Use: %+v", meta.Subscriptions)
	}
	doc, root := readGroupsNode(t, p)
	for _, groupName := range []string{"PROXY", "SMART"} {
		group := yamlutil.FindGroup(root, groupName)
		if group == nil {
			t.Fatalf("%s group missing", groupName)
		}
		if got := yamlutil.SeqToStr(yamlutil.MapGet(group, "use")); !reflect.DeepEqual(got, []string{"sub_a"}) {
			t.Fatalf("%s use = %v, want [sub_a]", groupName, got)
		}
		if yamlutil.MapGet(group, "include-all") != nil || yamlutil.MapGet(group, "include-all-providers") != nil {
			t.Fatalf("%s still contains include-all fields", groupName)
		}
	}
	if got := yamlutil.ScalarValue(yamlutil.MapGet(yamlutil.FindGroup(root, "PROXY"), "custom-field")); got != "keep-me" {
		t.Fatalf("custom field lost: %q", got)
	}
	if got := yamlutil.SeqToStr(yamlutil.MapGet(yamlutil.FindGroup(root, "OTHER"), "use")); !reflect.DeepEqual(got, []string{"manual"}) {
		t.Fatalf("unmanaged group use changed: %v", got)
	}
	providers := yamlutil.MapGet(root, "proxy-providers")
	if yamlutil.MapGet(providers, "sub_a") == nil || yamlutil.MapGet(providers, "sub_b") == nil {
		t.Fatalf("source must retain definitions for all subscriptions")
	}
	out, err := yamlutil.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.Contains(s, "# top comment") || !strings.Contains(s, "# keep this comment") {
		t.Fatalf("comments were lost:\n%s", s)
	}
	if !strings.Contains(s, "\n  - name: PROXY\n") {
		t.Fatalf("indentation is not 2 spaces:\n%s", s)
	}
}

func TestApplyActiveSubsSwitchAndRestart(t *testing.T) {
	p := newActiveSubsTestPaths(t)
	ops, _, _ := inactiveActiveSubsOps(t)
	if _, err := applyActiveSubsWithOps(p, "sub_a", ops); err != nil {
		t.Fatal(err)
	}
	startsCount := 0
	ops.running = func(paths.Paths) (bool, int) { return true, 42 }
	ops.stop = func(paths.Paths) (*proc.StopResult, error) {
		return &proc.StopResult{Stopped: true}, nil
	}
	ops.start = func(paths.Paths, proc.StartOptions) (*proc.StartResult, error) {
		startsCount++
		return &proc.StartResult{Running: true}, nil
	}
	op, err := applyActiveSubsWithOps(p, "sub_b", ops)
	if err != nil {
		t.Fatalf("use sub_b: %v", err)
	}
	if !op.Restarted || startsCount != 1 {
		t.Fatalf("restart not performed exactly once: op=%+v startsCount=%d", op, startsCount)
	}
	_, root := readGroupsNode(t, p)
	if got := yamlutil.SeqToStr(yamlutil.MapGet(yamlutil.FindGroup(root, "PROXY"), "use")); !reflect.DeepEqual(got, []string{"sub_b"}) {
		t.Fatalf("PROXY use = %v, want only sub_b", got)
	}
	meta, err := LoadMeta(p)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Subscriptions["sub_a"].Enabled || !meta.Subscriptions["sub_b"].Enabled {
		t.Fatalf("enabled flags wrong after switch: %+v", meta.Subscriptions)
	}
}

func TestApplyActiveSubsFallbackUsesFastBuild(t *testing.T) {
	p := newActiveSubsTestPaths(t)
	ops, _, _ := inactiveActiveSubsOps(t)
	buildCalls, fastCalls := 0, 0
	ops.build = func(paths.Paths) (*configx.BuildResult, error) {
		buildCalls++
		return &configx.BuildResult{Merged: map[string]any{
			"proxy-groups": []any{
				map[string]any{"name": "PROXY", "type": "select", "default-selected": "gone", "proxies": []any{"SMART"}},
			},
		}}, nil
	}
	ops.buildFast = func(paths.Paths) (*configx.BuildResult, error) {
		fastCalls++
		return &configx.BuildResult{Merged: map[string]any{}}, nil
	}
	if _, err := applyActiveSubsWithOps(p, "sub_a", ops); err != nil {
		t.Fatalf("Use sub_a with fallback: %v", err)
	}
	if buildCalls != 1 || fastCalls != 1 {
		t.Fatalf("buildCalls=%d fastCalls=%d, want 1/1", buildCalls, fastCalls)
	}
	_, root := readGroupsNode(t, p)
	if got := yamlutil.ScalarValue(yamlutil.MapGet(yamlutil.FindGroup(root, "PROXY"), "default-selected")); got != "SMART" {
		t.Fatalf("default-selected = %q, want SMART", got)
	}
}

func TestApplyActiveSubsRestartFailureRollsBack(t *testing.T) {
	p := newActiveSubsTestPaths(t)
	originalMeta, err := os.ReadFile(p.SubMeta())
	if err != nil {
		t.Fatal(err)
	}
	originalGroups, err := os.ReadFile(p.ConfigFragment("proxy-groups.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	ops, _, _ := inactiveActiveSubsOps(t)
	startsCount := 0
	ops.running = func(paths.Paths) (bool, int) { return true, 42 }
	ops.stop = func(paths.Paths) (*proc.StopResult, error) { return &proc.StopResult{Stopped: true}, nil }
	ops.start = func(paths.Paths, proc.StartOptions) (*proc.StartResult, error) {
		startsCount++
		if startsCount == 1 {
			return nil, errors.New("new config rejected")
		}
		return &proc.StartResult{Running: true}, nil
	}
	if _, err := applyActiveSubsWithOps(p, "sub_a", ops); err == nil {
		t.Fatal("restart failure should be returned")
	}
	if startsCount != 2 {
		t.Fatalf("expected failed start plus one recovery start, got %d", startsCount)
	}
	gotMeta, err := os.ReadFile(p.SubMeta())
	if err != nil {
		t.Fatal(err)
	}
	if string(gotMeta) != string(originalMeta) {
		t.Fatal("meta.json was not rolled back")
	}
	gotGroups, err := os.ReadFile(p.ConfigFragment("proxy-groups.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(gotGroups) != string(originalGroups) {
		t.Fatal("proxy-groups.yaml was not rolled back")
	}
}

func TestCurrentSubscriptionSelection(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	if err := os.MkdirAll(p.CacheDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	uiA := &UserInfo{Upload: 100, Download: 200, Total: 1000, Expire: 1800000000}
	meta := &Meta{Schema: 1, Subscriptions: map[string]*Sub{
		"甲": {Name: "甲", ProfileTitle: "机场甲", Enabled: true, NodeCount: 3, UserInfo: uiA},
		"乙": {Name: "乙", ProfileTitle: "机场乙", Enabled: true, NodeCount: 2},
		"丙": {Name: "丙", Enabled: false, NodeCount: 1},
	}}
	if err := SaveMeta(p, meta); err != nil {
		t.Fatal(err)
	}
	idx := &nodesx.Index{
		Schema: 1,
		Groups: []nodesx.Group{{Name: "PROXY", Type: "select", DefaultSelected: "乙-节点", Members: []string{"甲-节点", "乙-节点"}}},
		Nodes: map[string]nodesx.Node{
			"甲-节点": {Name: "甲-节点", Type: "vless", Provider: "甲"},
			"乙-节点": {Name: "乙-节点", Type: "vless", Provider: "乙"},
		},
	}
	if err := nodesx.Save(p, idx); err != nil {
		t.Fatal(err)
	}
	res, err := Current(p, "")
	if err != nil {
		t.Fatal(err)
	}
	if res.EnabledCount != 2 || res.Current == nil || res.Current.Name != "乙" || res.Current.Selection != "default_selected" {
		t.Fatalf("unexpected default selection: %+v %+v", res, res.Current)
	}
	res, _ = Current(p, "甲-节点")
	if res.Current.Name != "甲" || res.Current.Selection != "node" {
		t.Fatalf("node hint not honored: %+v", res.Current)
	}
	if res.Current.Used != 300 || res.Current.Total != 1000 || res.Current.Remaining == nil || *res.Current.Remaining != 700 || res.Current.Expire != 1800000000 {
		t.Fatalf("usage math wrong: %+v", res.Current)
	}
	res, _ = Current(p, "不存在")
	if res.Current.Name != "乙" || res.Current.Selection != "default_selected" {
		t.Fatalf("unknown hint fallback wrong: %+v", res.Current)
	}
	meta.Subscriptions["乙"].Enabled = false
	_ = SaveMeta(p, meta)
	res, _ = Current(p, "")
	if res.EnabledCount != 1 || res.Current == nil || res.Current.Name != "甲" || res.Current.Selection != "only_enabled" {
		t.Fatalf("only enabled wrong: %+v %+v", res, res.Current)
	}
	meta.Subscriptions["甲"].Enabled = false
	_ = SaveMeta(p, meta)
	res, _ = Current(p, "")
	if res.EnabledCount != 0 || res.Current != nil {
		t.Fatalf("expected none, got %+v", res)
	}
}

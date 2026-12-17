package subx

import (
	"encoding/base64"
	"os"
	"strings"
	"testing"

	"mihomoctl/internal/nodesx"
	"mihomoctl/internal/paths"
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

package subx

import (
	"testing"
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
	for _, ok := range []string{"demo", "sub-1", "A_b.c", "x"} {
		if err := validateName(ok); err != nil {
			t.Errorf("%q rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "../x", "a b", ".hidden", "a/b", "very-long-" + string(make([]byte, 60))} {
		if err := validateName(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

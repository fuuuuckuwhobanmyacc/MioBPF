package cmd

import (
	"strings"
	"testing"
)

func TestRenderAppsSpecCanonicalAndModeHeader(t *testing.T) {
	text, err := renderAppsSpec(appsApplySpec{
		Mode: "whitelist",
		Entries: []appsApplyEntry{
			{UserID: 0, Package: "com.example.a", Mode: "proxy"},
			{UserID: 0, Package: "com.example.b", Mode: "bypass"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "# app-policy-mode: whitelist\n") {
		t.Fatalf("mode header missing: %q", text)
	}
	if !strings.Contains(text, "0:com.example.a proxy\n") || !strings.Contains(text, "0:com.example.b bypass\n") {
		t.Fatalf("entries missing: %q", text)
	}
}

func TestRenderAppsSpecRejectsBadDrafts(t *testing.T) {
	cases := []appsApplySpec{
		{Mode: "whitelist", Entries: []appsApplyEntry{{UserID: 0, Package: "com.example.a", Mode: "proxy"}, {UserID: 0, Package: "com.example.a", Mode: "proxy"}}},
		{Mode: "whitelist", Entries: []appsApplyEntry{{UserID: 0, Package: "com.example.a", Mode: "proxy"}, {UserID: 0, Package: "com.example.a", Mode: "bypass"}, {UserID: 0, Package: "com.example.a", Mode: "bypass"}}},
		{Mode: "whitelist", Entries: []appsApplyEntry{{UserID: 0, Package: "com.miobpf.manager", Mode: "proxy"}}},
		{Mode: "bogus"},
		{Mode: "whitelist", Entries: []appsApplyEntry{{UserID: -1, Package: "com.example.a", Mode: "proxy"}}},
		{Mode: "whitelist", Entries: []appsApplyEntry{{UserID: 0, Package: "bad package!", Mode: "proxy"}}},
	}
	for i, spec := range cases {
		if _, err := renderAppsSpec(spec); err == nil {
			t.Errorf("case %d: expected error: %+v", i, spec)
		}
	}
}

func TestRenderAppsSpecKeepsBothListsAndAllowsEmptyWhitelist(t *testing.T) {
	// A blacklist draft keeps the dormant whitelist list, and a whitelist draft
	// keeps the dormant blacklist list. The same key may appear once in each.
	for _, spec := range []appsApplySpec{
		{Mode: "blacklist", Entries: []appsApplyEntry{{UserID: 0, Package: "com.example.a", Mode: "proxy"}}},
		{Mode: "whitelist", Entries: nil},
		{Mode: "whitelist", Entries: []appsApplyEntry{{UserID: 0, Package: "com.example.a", Mode: "proxy"}, {UserID: 0, Package: "com.example.a", Mode: "bypass"}}},
	} {
		text, err := renderAppsSpec(spec)
		if err != nil {
			t.Fatalf("valid draft rejected: %+v: %v", spec, err)
		}
		if !strings.Contains(text, "# app-policy-mode: "+spec.Mode+"\n") {
			t.Fatalf("mode header missing: %q", text)
		}
	}
}

func TestAppsApplyRequiresStdin(t *testing.T) {
	setAutostartTestEnv(t)
	if _, err := cmdApps([]string{"apply", "--format", "json"}, nil); err == nil {
		t.Fatal("apps apply without stdin must fail")
	}
	if _, err := cmdApps([]string{"apply", "--format", "yaml"}, strings.NewReader("{}")); err == nil {
		t.Fatal("apps apply invalid format must fail")
	}
}

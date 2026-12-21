package cmd

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"mihomoctl/internal/configx"
	"mihomoctl/internal/yamlutil"
)

// dnsNode parses a minimal dns.yaml fragment and returns its dns mapping node.
func dnsNode(t *testing.T, yaml string) *yaml.Node {
	t.Helper()
	doc, err := yamlutil.Parse([]byte(yaml))
	if err != nil {
		t.Fatalf("parse yaml: %v", err)
	}
	root, err := yamlutil.Root(doc)
	if err != nil {
		t.Fatalf("root: %v", err)
	}
	dns := yamlutil.MapGet(root, "dns")
	if dns == nil {
		t.Fatalf("no dns mapping in fragment")
	}
	return dns
}

// proxyValues collects the #PROXY nameserver values in document order.
func proxyValues(dns *yaml.Node) []string {
	var out []string
	for _, n := range proxyNameserverNodes(dns) {
		out = append(out, n.Value)
	}
	return out
}

func TestSetDualStackOffSuppressesAAAAOnlyOnProxy(t *testing.T) {
	const fragment = `# keep dns comment
dns:
  enable: true
  ipv6: true
  nameserver:
    - https://cn.example/dns-query
    - https://dns.google/dns-query#PROXY
  nameserver-policy:
    "+.3gppnetwork.org":
      - https://direct.example/dns-query
`
	// Parse the full document so we can verify the user's top-level comment
	// survives the write-back (setDualStack only mutates nodes, never text).
	doc, err := yamlutil.Parse([]byte(fragment))
	if err != nil {
		t.Fatalf("parse yaml: %v", err)
	}
	root, err := yamlutil.Root(doc)
	if err != nil {
		t.Fatalf("root: %v", err)
	}
	dns := yamlutil.MapGet(root, "dns")

	// In the OFF state, proxy entries carry the AAAA filter, domestic and
	// direct/domain-scoped entries never do.
	if !configx.HasProxyAAAAFilter("https://dns.google/dns-query#PROXY&disable-qtype-28=true") {
		t.Fatal("configx.HasProxyAAAAFilter must recognize disable-qtype-28=true")
	}
	if changed := setDualStack(dns, false); !changed {
		t.Fatal("setDualStack(off) should have added the proxy AAAA filter")
	}
	if got := strings.TrimSpace(yamlutil.ScalarValue(yamlutil.MapGet(dns, "ipv6"))); got != "true" {
		t.Fatalf("ipv6 = %q, want true", got)
	}
	vals := proxyValues(dns)
	if len(vals) != 1 || !strings.HasSuffix(vals[0], "#PROXY&disable-qtype-28=true") {
		t.Fatalf("proxy nameserver = %v, want suffix #PROXY&disable-qtype-28=true", vals)
	}
	// Domestic + 3gpp direct entries and the user comment must remain untouched.
	raw, err := yamlutil.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, keep := range []string{"https://cn.example/dns-query", "https://direct.example/dns-query", "# keep dns comment"} {
		if !strings.Contains(string(raw), keep) {
			t.Fatalf("lost %q after setDualStack(off):\n%s", keep, raw)
		}
	}
}

func TestSetDualStackOnRemovesFilterAndIsIdempotent(t *testing.T) {
	const fragment = `dns:
  ipv6: true
  nameserver:
    - https://dns.google/dns-query#PROXY
`
	dns := dnsNode(t, fragment)
	setDualStack(dns, false) // establish the OFF baseline
	// Turning ON removes the filter.
	if changed := setDualStack(dns, true); !changed {
		t.Fatal("setDualStack(on) should have removed the proxy AAAA filter")
	}
	vals := proxyValues(dns)
	if len(vals) != 1 || strings.Contains(vals[0], "disable-qtype-28") || strings.Contains(vals[0], "disable-ipv6") {
		t.Fatalf("proxy nameserver still filtered after ON: %v", vals)
	}
	// A second ON is a no-op.
	if changed := setDualStack(dns, true); changed {
		t.Fatal("second setDualStack(on) must be a no-op")
	}
}

func TestSetDualStackRoundTripOffOnOff(t *testing.T) {
	const fragment = `dns:
  ipv6: true
  nameserver:
    - https://dns.google/dns-query#PROXY
`
	dns := dnsNode(t, fragment)
	before := proxyValues(dns)

	setDualStack(dns, false)
	off := proxyValues(dns)
	if len(off) != 1 || !strings.HasSuffix(off[0], "#PROXY&disable-qtype-28=true") {
		t.Fatalf("after OFF: %v", off)
	}

	setDualStack(dns, true)
	on := proxyValues(dns)
	if len(on) != 1 || on[0] != before[0] {
		t.Fatalf("after ON: %v, want original %v", on, before)
	}

	setDualStack(dns, false)
	again := proxyValues(dns)
	if len(again) != 1 || again[0] != off[0] {
		t.Fatalf("after second OFF: %v, want %v", again, off)
	}
	// The switch must not duplicate the filter across a full round trip.
	if strings.Count(again[0], "disable-qtype-28=true") != 1 {
		t.Fatalf("filter duplicated after round trip: %q", again[0])
	}
}

func TestSetDualStackKeepsExistingFragmentParams(t *testing.T) {
	// A #PROXY URL may carry other fragment parameters. Switching must keep
	// them intact and append/remove only the AAAA filter token.
	const fragment = `dns:
  ipv6: true
  nameserver:
    - https://dns.google/dns-query#PROXY&foo=bar&baz=qux
`
	dns := dnsNode(t, fragment)
	wantOff := "https://dns.google/dns-query#PROXY&foo=bar&baz=qux&disable-qtype-28=true"
	wantOn := "https://dns.google/dns-query#PROXY&foo=bar&baz=qux"

	setDualStack(dns, false)
	if got := proxyValues(dns); len(got) != 1 || got[0] != wantOff {
		t.Fatalf("after OFF: %v, want %q", got, wantOff)
	}
	setDualStack(dns, true)
	if got := proxyValues(dns); len(got) != 1 || got[0] != wantOn {
		t.Fatalf("after ON: %v, want %q", got, wantOn)
	}
	// Explicit disable-qtype-28=false is intentionally NOT treated as an AAAA
	// filter by hasProxyAAAAFilter (it only recognizes =true); that edge case
	// is out of scope for Phase 3 and must not change production logic here.
}

func TestSetDualStackRemovesBothFilterTokens(t *testing.T) {
	const fragment = `dns:
  ipv6: false
  nameserver:
    - https://dns.google/dns-query#PROXY&disable-ipv6=true
`
	dns := dnsNode(t, fragment)
	// ipv6:false is normalized to true by the switch.
	if changed := setDualStack(dns, true); !changed {
		t.Fatal("setDualStack(on) should normalize ipv6 and remove disable-ipv6")
	}
	if got := strings.TrimSpace(yamlutil.ScalarValue(yamlutil.MapGet(dns, "ipv6"))); got != "true" {
		t.Fatalf("ipv6 = %q, want true", got)
	}
	if got := proxyValues(dns); len(got) != 1 || strings.Contains(got[0], "disable-ipv6") {
		t.Fatalf("disable-ipv6 token not removed: %v", got)
	}
}

package configx

import (
	"os"
	"strings"
	"testing"
)

const appPolicyOldDNS = `# keep dns comment
dns:
  enable: true
  enhanced-mode: fake-ip
  fake-ip-range: 198.18.0.1/16
  fake-ip-filter:
    - "*.lan"
  nameserver:
    - https://keep.example/dns-query
  nameserver-policy:
    "+.keep.example":
      - https://keep.example/dns-query
`

const appPolicyOldInbound = `listeners:
  - name: ebpf-inbound
    type: ebpf
    local:
      data-plane: cgroup
      dns-mode: respect_policy
      exclude-uid: [0, 1001]
custom-top-level: keep-me
`

const appPolicyOldBase = `# keep base comment
mode: rule
custom-top-level: keep-me
`

func TestMigrateAppPolicyNetworkingRewritesOldConfigAndIsIdempotent(t *testing.T) {
	p := migrationTestPaths(t)
	for name, data := range map[string]string{
		"dns.yaml":     appPolicyOldDNS,
		"inbound.yaml": appPolicyOldInbound,
		"base.yaml":    appPolicyOldBase,
	} {
		if err := os.WriteFile(p.ConfigFragment(name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	res, err := MigrateAppPolicyNetworking(p)
	if err != nil {
		t.Fatalf("MigrateAppPolicyNetworking: %v", err)
	}
	if !res.DNSChanged || !res.InboundChanged || !res.SnifferChanged {
		t.Fatalf("migration result did not report all changes: %+v", res)
	}
	dns := readMigrationFile(t, p.ConfigFragment("dns.yaml"))
	for _, want := range []string{"# keep dns comment", "enhanced-mode: redir-host", "https://keep.example/dns-query"} {
		if !strings.Contains(dns, want) {
			t.Errorf("dns.yaml missing %q:\n%s", want, dns)
		}
	}
	for _, gone := range []string{"enhanced-mode: fake-ip", "fake-ip-range", "fake-ip-filter"} {
		if strings.Contains(dns, gone) {
			t.Errorf("dns.yaml still contains %q:\n%s", gone, dns)
		}
	}
	inbound := readMigrationFile(t, p.ConfigFragment("inbound.yaml"))
	for _, want := range []string{"dns-mode: hijack", "data-plane: cgroup", "custom-top-level: keep-me"} {
		if !strings.Contains(inbound, want) {
			t.Errorf("inbound.yaml missing %q:\n%s", want, inbound)
		}
	}
	base := readMigrationFile(t, p.ConfigFragment("base.yaml"))
	for _, want := range []string{"# keep base comment", "sniffer:", "enable: true", "force-dns-mapping: true", "parse-pure-ip: true", "override-destination: true", "HTTP:", "TLS:", "QUIC:", "8080-8880"} {
		if !strings.Contains(base, want) {
			t.Errorf("base.yaml missing %q:\n%s", want, base)
		}
	}

	second, err := MigrateAppPolicyNetworking(p)
	if err != nil {
		t.Fatalf("second migration: %v", err)
	}
	if second.DNSChanged || second.InboundChanged || second.SnifferChanged {
		t.Fatalf("migration is not idempotent: %+v", second)
	}
}

func TestMigrateAppPolicyNetworkingKeepsCustomSniffPorts(t *testing.T) {
	p := migrationTestPaths(t)
	if err := os.WriteFile(p.ConfigFragment("base.yaml"), []byte(`sniffer:
  enable: true
  sniff:
    TLS:
      ports: ["9443"]
`), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := MigrateAppPolicyNetworking(p); err != nil {
		t.Fatalf("migration: %v", err)
	}
	base := readMigrationFile(t, p.ConfigFragment("base.yaml"))
	if !strings.Contains(base, "9443") {
		t.Fatalf("custom TLS port was overwritten:\n%s", base)
	}
	if strings.Count(base, "9443") != 1 {
		t.Fatalf("unexpected custom TLS port count:\n%s", base)
	}
}

func TestMigrateAppPolicyDNSDefaultsToDualStackOn(t *testing.T) {
	p := migrationTestPaths(t)
	old := `dns:
  enable: true
  enhanced-mode: fake-ip
  ipv6: false
  nameserver:
    - https://dns.google/dns-query#PROXY
    - https://cloudflare-dns.com/dns-query#PROXY
  nameserver-policy:
    "+.play.example":
      - https://dns.google/dns-query#PROXY
    rule-set:cn_domain:
      - https://dns.alidns.com/dns-query
`
	path := p.ConfigFragment("dns.yaml")
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := MigrateAppPolicyNetworking(p)
	if err != nil {
		t.Fatal(err)
	}
	if !res.DNSChanged {
		t.Fatal("legacy DNS config should be migrated")
	}
	got := readMigrationFile(t, path)
	for _, want := range []string{
		"enhanced-mode: redir-host",
		"ipv6: true",
		"https://dns.google/dns-query#PROXY\n",
		"https://cloudflare-dns.com/dns-query#PROXY\n",
		"https://dns.alidns.com/dns-query",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("migrated DNS config missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "disable-qtype-28=true") || strings.Contains(got, "disable-ipv6=true") {
		t.Fatalf("legacy migration must default global dual-stack ON without AAAA filters:\n%s", got)
	}
	if strings.Contains(got, "https://dns.alidns.com/dns-query#PROXY") {
		t.Fatalf("domestic/direct DNS must stay direct:\n%s", got)
	}
	// The switch's OFF state is ipv6:true plus a proxy-DoH AAAA filter. Once
	// written, a later init/migration must preserve it instead of flipping ON.
	off := strings.ReplaceAll(got, "#PROXY", "#PROXY&disable-qtype-28=true")
	if err := os.WriteFile(path, []byte(off), 0o600); err != nil {
		t.Fatal(err)
	}
	second, err := MigrateAppPolicyNetworking(p)
	if err != nil {
		t.Fatal(err)
	}
	if after := readMigrationFile(t, path); after != off {
		t.Fatalf("migration changed an explicit dual-stack OFF config:\n%s", after)
	}
	if second.DNSChanged {
		t.Fatal("migration should be a no-op for an explicit dual-stack OFF config with ipv6=true")
	}
}

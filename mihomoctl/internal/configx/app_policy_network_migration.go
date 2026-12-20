package configx

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"mihomoctl/internal/fsx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/yamlutil"
)

// AppPolicyNetworkMigrationResult describes the idempotent config rewrite that
// moves existing installations to the app-policy-compatible networking mode.
type AppPolicyNetworkMigrationResult struct {
	DNSChanged     bool     `json:"dns_changed,omitempty"`
	InboundChanged bool     `json:"inbound_changed,omitempty"`
	SnifferChanged bool     `json:"sniffer_changed,omitempty"`
	Warnings       []string `json:"warnings,omitempty"`
}

// MigrateAppPolicyNetworking normalizes existing config fragments for
// hijack + redir-host + sniffer. Defaults only cover fresh installs; init
// preserves existing config/*.yaml, so an upgrade needs this explicit,
// comment-preserving, idempotent rewrite. runtime apppolicy.Apply also enforces
// the same fields so direct `apps apply` on an untouched config is safe.
func MigrateAppPolicyNetworking(p paths.Paths) (*AppPolicyNetworkMigrationResult, error) {
	res := &AppPolicyNetworkMigrationResult{}

	changed, warnings, err := migrateAppPolicyFragment(p.ConfigFragment("dns.yaml"), migrateAppPolicyDNS)
	if err != nil {
		return res, err
	}
	res.DNSChanged = changed
	res.Warnings = append(res.Warnings, warnings...)

	changed, warnings, err = migrateAppPolicyFragment(p.ConfigFragment("inbound.yaml"), migrateAppPolicyInbound)
	if err != nil {
		return res, err
	}
	res.InboundChanged = changed
	res.Warnings = append(res.Warnings, warnings...)

	changed, warnings, err = migrateAppPolicyFragment(p.ConfigFragment("base.yaml"), migrateAppPolicySniffer)
	if err != nil {
		return res, err
	}
	res.SnifferChanged = changed
	res.Warnings = append(res.Warnings, warnings...)
	return res, nil
}

func migrateAppPolicyFragment(path string, fn func([]byte) ([]byte, []string, error)) (bool, []string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil, nil
		}
		return false, nil, fmt.Errorf("read %s: %w", path, err)
	}
	out, warnings, err := fn(data)
	if err != nil {
		return false, []string{fmt.Sprintf("%s: %v", path, err)}, nil
	}
	if string(out) == string(data) {
		return false, warnings, nil
	}
	if err := fsx.AtomicWriteFile(path, out, 0o600); err != nil {
		return false, nil, fmt.Errorf("write %s: %w", path, err)
	}
	return true, warnings, nil
}

func migrateAppPolicyDNS(data []byte) ([]byte, []string, error) {
	doc, err := yamlutil.Parse(data)
	if err != nil {
		return nil, nil, err
	}
	root, err := yamlutil.Root(doc)
	if err != nil {
		return nil, nil, err
	}
	dns := yamlutil.MapGet(root, "dns")
	if dns == nil || dns.Kind != yaml.MappingNode {
		return nil, nil, fmt.Errorf("dns is not a YAML mapping")
	}
	changed := false
	// redir-host returns the real IP from mihomo's DNS while keeping the TCP/UDP
	// UID policy effective. fake-ip destinations would be force-intercepted.
	if strings.TrimSpace(yamlutil.ScalarValue(yamlutil.MapGet(dns, "enhanced-mode"))) != "redir-host" {
		yamlutil.MapSet(dns, "enhanced-mode", yamlutil.StrNode("redir-host"))
		changed = true
	}
	for _, key := range []string{"fake-ip-range", "fake-ip-range6", "fake-ip-filter-mode", "fake-ip-filter"} {
		if yamlutil.MapGet(dns, key) != nil {
			yamlutil.MapDelete(dns, key)
			changed = true
		}
	}
	// Route-aware AAAA: dns.ipv6=true is always required. Starting with v1.1.1
	// the global dual-stack switch defaults to ON, so legacy ipv6:false configs
	// are normalized to ipv6:true without adding any per-upstream AAAA filter.
	// The optional OFF state (written by `dns ipv6 off`) is ipv6:true plus a
	// proxy-DoH filter; once ipv6 is true this migration leaves that choice
	// untouched so a later init never turns a user's explicit OFF back on.
	if strings.TrimSpace(yamlutil.ScalarValue(yamlutil.MapGet(dns, "ipv6"))) != "true" {
		yamlutil.MapSet(dns, "ipv6", yamlutil.BoolNode(true))
		changed = true
	}
	if !changed {
		return data, nil, nil
	}
	out, err := yamlutil.Marshal(doc)
	if err != nil {
		return nil, nil, err
	}
	return out, nil, nil
}

func migrateAppPolicyInbound(data []byte) ([]byte, []string, error) {
	doc, err := yamlutil.Parse(data)
	if err != nil {
		return nil, nil, err
	}
	root, err := yamlutil.Root(doc)
	if err != nil {
		return nil, nil, err
	}
	listeners := yamlutil.MapGet(root, "listeners")
	if listeners == nil || listeners.Kind != yaml.SequenceNode {
		return nil, []string{"inbound.yaml has no listeners sequence"}, nil
	}
	var ebpf *yaml.Node
	for _, l := range listeners.Content {
		if l.Kind == yaml.MappingNode && yamlutil.ScalarValue(yamlutil.MapGet(l, "type")) == "ebpf" {
			ebpf = l
			break
		}
	}
	if ebpf == nil {
		return nil, []string{"inbound.yaml has no type=ebpf listener"}, nil
	}
	local := yamlutil.MapEnsure(ebpf, "local")
	if strings.TrimSpace(yamlutil.ScalarValue(yamlutil.MapGet(local, "dns-mode"))) == "hijack" {
		return data, nil, nil
	}
	yamlutil.MapSet(local, "dns-mode", yamlutil.StrNode("hijack"))
	out, err := yamlutil.Marshal(doc)
	if err != nil {
		return nil, nil, err
	}
	return out, nil, nil
}

var appPolicySniffPorts = map[string][]string{
	"HTTP": {"80", "8080-8880"},
	"TLS":  {"443", "8443"},
	"QUIC": {"443", "8443"},
}

func migrateAppPolicySniffer(data []byte) ([]byte, []string, error) {
	doc, err := yamlutil.Parse(data)
	if err != nil {
		return nil, nil, err
	}
	root, err := yamlutil.Root(doc)
	if err != nil {
		return nil, nil, err
	}
	sniffer := yamlutil.MapEnsure(root, "sniffer")
	changed := setYAMLTrue(sniffer, "enable")
	changed = setYAMLTrue(sniffer, "force-dns-mapping") || changed
	changed = setYAMLTrue(sniffer, "parse-pure-ip") || changed
	changed = setYAMLTrue(sniffer, "override-destination") || changed
	sniff := yamlutil.MapEnsure(sniffer, "sniff")

	for _, protocol := range []string{"HTTP", "TLS", "QUIC"} {
		cfg := yamlutil.MapGet(sniff, protocol)
		if cfg == nil || cfg.Kind != yaml.MappingNode {
			cfg = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			yamlutil.MapSet(sniff, protocol, cfg)
			changed = true
		}
		if yamlutil.MapGet(cfg, "ports") == nil {
			yamlutil.MapSet(cfg, "ports", yamlutil.StrSeq(appPolicySniffPorts[protocol]))
			changed = true
		}
		changed = setYAMLTrue(cfg, "override-destination") || changed
	}
	if !changed {
		return data, nil, nil
	}
	out, err := yamlutil.Marshal(doc)
	if err != nil {
		return nil, nil, err
	}
	return out, nil, nil
}

func setYAMLTrue(m *yaml.Node, key string) bool {
	n := yamlutil.MapGet(m, key)
	if n != nil && n.Kind == yaml.ScalarNode && strings.EqualFold(strings.TrimSpace(n.Value), "true") {
		return false
	}
	yamlutil.MapSet(m, key, yamlutil.BoolNode(true))
	return true
}

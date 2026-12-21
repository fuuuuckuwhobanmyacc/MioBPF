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

var playRuleExceptions = []string{
	"DOMAIN-SUFFIX,xn--ngstr-lra8j.com,PROXY",
	"DOMAIN-SUFFIX,googleapis.cn,PROXY",
	"DOMAIN-SUFFIX,gvt0.com,PROXY",
	"DOMAIN-SUFFIX,gvt1.com,PROXY",
	"DOMAIN-SUFFIX,gvt2.com,PROXY",
	"DOMAIN-SUFFIX,gvt3.com,PROXY",
	"DOMAIN-SUFFIX,googleusercontent.com,PROXY",
	"DOMAIN-SUFFIX,googleapis.com,PROXY",
}

type playDNSException struct {
	Key     string
	Servers []string
}

var playDNSExceptions = []playDNSException{
	{Key: "+.xn--ngstr-lra8j.com", Servers: proxyPlayDNS},
	{Key: "+.googleapis.cn", Servers: proxyPlayDNS},
	{Key: "+.gvt0.com", Servers: proxyPlayDNS},
	{Key: "+.gvt1.com", Servers: proxyPlayDNS},
	{Key: "+.gvt2.com", Servers: proxyPlayDNS},
	{Key: "+.gvt3.com", Servers: proxyPlayDNS},
	{Key: "+.googleusercontent.com", Servers: proxyPlayDNS},
	{Key: "+.googleapis.com", Servers: proxyPlayDNS},
}

// playRuleToDNSPolicyKey maps a DOMAIN-SUFFIX rule to its nameserver-policy
// key. Used by the consistency test so the two exception lists cannot drift.
func playRuleToDNSPolicyKey(rule string) (string, bool) {
	const prefix = "DOMAIN-SUFFIX,"
	const suffix = ",PROXY"
	if !strings.HasPrefix(rule, prefix) || !strings.HasSuffix(rule, suffix) {
		return "", false
	}
	domain := strings.TrimSuffix(strings.TrimPrefix(rule, prefix), suffix)
	return "+." + domain, true
}

var proxyPlayDNS = []string{
	"https://dns.google/dns-query#PROXY",
	"https://cloudflare-dns.com/dns-query#PROXY",
}

// PlayMigrationResult reports what an idempotent init migration added. Warnings
// describe fragments that were left untouched rather than making module init fail.
type PlayMigrationResult struct {
	RulesAdded []string `json:"rules_added,omitempty"`
	DNSAdded   []string `json:"dns_added,omitempty"`
	Warnings   []string `json:"warnings,omitempty"`
}

type playFragmentMigrator func([]byte) ([]byte, []string, error)

// MigratePlayExceptions fills only the missing Play routing/DNS exceptions in
// existing config/rules.yaml and config/dns.yaml. User fields, existing values,
// rule order, and comments are preserved; a second run is a no-op.
func MigratePlayExceptions(p paths.Paths) (*PlayMigrationResult, error) {
	res := &PlayMigrationResult{}
	added, warnings, err := migratePlayFragment(p.ConfigFragment("rules.yaml"), migratePlayRules)
	if err != nil {
		return res, err
	}
	res.RulesAdded = added
	res.Warnings = append(res.Warnings, warnings...)

	added, warnings, err = migratePlayFragment(p.ConfigFragment("dns.yaml"), migratePlayDNS)
	if err != nil {
		return res, err
	}
	res.DNSAdded = added
	res.Warnings = append(res.Warnings, warnings...)
	return res, nil
}

func migratePlayFragment(path string, fn playFragmentMigrator) ([]string, []string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, nil
		}
		return nil, nil, fmt.Errorf("read %s: %w", path, err)
	}
	out, added, err := fn(data)
	if err != nil {
		return nil, []string{fmt.Sprintf("%s: %v", path, err)}, nil
	}
	if len(added) == 0 {
		return nil, nil, nil
	}
	if err := fsx.AtomicWriteFile(path, out, 0o600); err != nil {
		return nil, nil, fmt.Errorf("write %s: %w", path, err)
	}
	return added, nil, nil
}

func migratePlayRules(data []byte) ([]byte, []string, error) {
	doc, err := yamlutil.Parse(data)
	if err != nil {
		return nil, nil, err
	}
	root, err := yamlutil.Root(doc)
	if err != nil {
		return nil, nil, err
	}
	rules := yamlutil.MapGet(root, "rules")
	if rules == nil || rules.Kind != yaml.SequenceNode {
		return nil, nil, fmt.Errorf("rules is not a YAML sequence")
	}

	existing := map[string]bool{}
	insertAt := -1
	for i, item := range rules.Content {
		if item.Kind != yaml.ScalarNode {
			continue
		}
		existing[item.Value] = true
		if item.Value == "RULE-SET,cn_domain,DIRECT" && insertAt < 0 {
			insertAt = i
		}
	}
	missing := make([]string, 0, len(playRuleExceptions))
	for _, rule := range playRuleExceptions {
		if !existing[rule] {
			missing = append(missing, rule)
		}
	}
	if len(missing) == 0 {
		return data, nil, nil
	}
	if insertAt < 0 {
		insertAt = 0
	}

	nodes := make([]*yaml.Node, 0, len(missing))
	for i, rule := range missing {
		n := yamlutil.StrNode(rule)
		if i == 0 {
			n.HeadComment = "Google Play 调度/CDN 例外（mihomoctl init 自动补齐）"
		}
		nodes = append(nodes, n)
	}
	content := make([]*yaml.Node, 0, len(rules.Content)+len(nodes))
	content = append(content, rules.Content[:insertAt]...)
	content = append(content, nodes...)
	content = append(content, rules.Content[insertAt:]...)
	rules.Content = content

	out, err := yamlutil.Marshal(doc)
	if err != nil {
		return nil, nil, err
	}
	return out, missing, nil
}

func migratePlayDNS(data []byte) ([]byte, []string, error) {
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
	policy := yamlutil.MapGet(dns, "nameserver-policy")
	if policy == nil {
		policy = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		yamlutil.MapSet(dns, "nameserver-policy", policy)
	} else if policy.Kind != yaml.MappingNode {
		return nil, nil, fmt.Errorf("dns.nameserver-policy is not a YAML mapping")
	}

	existing := map[string]bool{}
	insertAt := -1
	for i := 0; i+1 < len(policy.Content); i += 2 {
		key := policy.Content[i]
		if key.Kind != yaml.ScalarNode {
			continue
		}
		existing[key.Value] = true
		if key.Value == "rule-set:cn_domain" && insertAt < 0 {
			insertAt = i
		}
	}
	missing := make([]playDNSException, 0, len(playDNSExceptions))
	for _, entry := range playDNSExceptions {
		if !existing[entry.Key] {
			missing = append(missing, entry)
		}
	}
	if len(missing) == 0 {
		return data, nil, nil
	}
	if insertAt < 0 {
		insertAt = 0
	}

	nodes := make([]*yaml.Node, 0, len(missing)*2)
	for i, entry := range missing {
		key := yamlutil.StrNode(entry.Key)
		key.Style = yaml.DoubleQuotedStyle
		if i == 0 {
			key.HeadComment = "Google Play 调度/CDN 域名：强制经代理 DoH（mihomoctl init 自动补齐）"
		}
		nodes = append(nodes, key, yamlutil.StrSeq(entry.Servers))
	}
	content := make([]*yaml.Node, 0, len(policy.Content)+len(nodes))
	content = append(content, policy.Content[:insertAt]...)
	content = append(content, nodes...)
	content = append(content, policy.Content[insertAt:]...)
	policy.Content = content

	out, err := yamlutil.Marshal(doc)
	if err != nil {
		return nil, nil, err
	}
	keys := make([]string, 0, len(missing))
	for _, entry := range missing {
		keys = append(keys, entry.Key)
	}
	return out, keys, nil
}

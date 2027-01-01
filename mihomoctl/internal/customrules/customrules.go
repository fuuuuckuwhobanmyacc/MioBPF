// Package customrules stores the controller-managed custom routing rules
// (config/custom-rules.json) and renders them into mihomo rules and
// nameserver-policy entries.
//
// The JSON file is the single source of truth for the App rule editor. It is
// deliberately separate from config/custom.yaml: hand-written YAML keeps
// working untouched, and the App never rewrites it.
package customrules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"unicode"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/paths"
)

const (
	SchemaVersion = 1
	MaxRules      = 500
	MaxNoteLen    = 200
)

// Actions.
const (
	ActionProxy  = "PROXY"
	ActionDirect = "DIRECT"
	ActionReject = "REJECT"
)

// Match types.
const (
	TypeDomainSuffix  = "DOMAIN-SUFFIX"
	TypeDomain        = "DOMAIN"
	TypeDomainKeyword = "DOMAIN-KEYWORD"
	TypeIPCIDR        = "IP-CIDR"
	TypeIPCIDR6       = "IP-CIDR6"
	TypeDSTPort       = "DST-PORT"
)

// DNS server lists mirror module/defaults/dns.yaml (kept in sync by tests).
var (
	ProxyDNS = []string{
		"https://dns.google/dns-query#PROXY",
		"https://cloudflare-dns.com/dns-query#PROXY",
	}
	DirectDNS = []string{
		"https://dns.alidns.com/dns-query",
		"https://doh.pub/dns-query",
	}
)

// AAAAFilter is the per-upstream mihomo parameter appended when the global
// dual-stack switch is OFF (overseas AAAA suppressed, domestic kept).
const AAAAFilter = "&disable-qtype-28=true"

// Rule is one user-defined routing rule.
type Rule struct {
	ID      string `json:"id"`
	Enabled bool   `json:"enabled"`
	Action  string `json:"action"`
	Type    string `json:"type"`
	Value   string `json:"value"`
	Note    string `json:"note,omitempty"`
}

// File is the on-disk schema.
type File struct {
	Schema int    `json:"schema"`
	Rules  []Rule `json:"rules"`
}

// Empty returns an empty, valid file value.
func Empty() *File {
	return &File{Schema: SchemaVersion, Rules: []Rule{}}
}

// Load reads config/custom-rules.json. A missing file is an empty rule list;
// a corrupt or unsupported file is an error (fail closed rather than silently
// dropping rules such as REJECT).
func Load(p paths.Paths) (*File, error) {
	path := p.CustomRulesFile()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Empty(), nil
		}
		return nil, errs.Wrap(errs.CodeInternal, err, "read custom-rules.json")
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return Empty(), nil
	}
	var f File
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if derr := dec.Decode(&f); derr != nil {
		return nil, errs.New(errs.CodeCorrupt, "custom-rules.json is corrupt: %v", derr)
	}
	var trailing any
	if derr := dec.Decode(&trailing); derr == nil {
		return nil, errs.New(errs.CodeCorrupt, "custom-rules.json has trailing data")
	}
	if f.Schema != SchemaVersion {
		return nil, errs.New(errs.CodeCorrupt, "custom-rules.json schema %d is not supported (want %d)", f.Schema, SchemaVersion)
	}
	normalized, nerr := Normalize(f.Rules)
	if nerr != nil {
		return nil, errs.New(errs.CodeCorrupt, "custom-rules.json is invalid: %v", nerr)
	}
	return &File{Schema: SchemaVersion, Rules: normalized}, nil
}

// Save writes the file atomically (temp file + fsync + rename) with 0600.
func Save(p paths.Paths, f *File) error {
	if f == nil {
		f = Empty()
	}
	out := &File{Schema: SchemaVersion, Rules: f.Rules}
	if out.Rules == nil {
		out.Rules = []Rule{}
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return errs.Wrap(errs.CodeInternal, err, "marshal custom-rules.json")
	}
	data = append(data, '\n')
	if werr := fsx.AtomicWriteFile(p.CustomRulesFile(), data, 0o600); werr != nil {
		return errs.Wrap(errs.CodeInternal, werr, "write custom-rules.json")
	}
	return nil
}

// Normalize validates every rule, canonicalizes values, enforces unique IDs
// and rejects conflicting duplicates. The returned slice keeps input order.
func Normalize(rules []Rule) ([]Rule, error) {
	if len(rules) > MaxRules {
		return nil, errs.New(errs.CodeValidate, "too many rules: %d (max %d)", len(rules), MaxRules)
	}
	out := make([]Rule, 0, len(rules))
	seenID := map[string]bool{}
	seenValue := map[string]string{} // "type|value" -> action
	for i, raw := range rules {
		r := Rule{
			ID:      strings.TrimSpace(raw.ID),
			Enabled: raw.Enabled,
			Action:  normalizeAction(raw.Action),
			Type:    strings.ToUpper(strings.TrimSpace(raw.Type)),
			Value:   strings.TrimSpace(raw.Value),
			Note:    strings.TrimSpace(raw.Note),
		}
		if !validID(r.ID) {
			return nil, errs.New(errs.CodeValidate, "rule #%d: id %q must be 4-64 chars of [A-Za-z0-9_-]", i+1, r.ID)
		}
		if seenID[r.ID] {
			return nil, errs.New(errs.CodeValidate, "duplicate rule id %q", r.ID)
		}
		seenID[r.ID] = true
		if r.Note != "" {
			if len([]rune(r.Note)) > MaxNoteLen {
				return nil, errs.New(errs.CodeValidate, "rule %s: note is longer than %d characters", r.ID, MaxNoteLen)
			}
			if hasControl(r.Note) {
				return nil, errs.New(errs.CodeValidate, "rule %s: note must not contain control characters or newlines", r.ID)
			}
		}
		switch r.Action {
		case ActionProxy, ActionDirect, ActionReject:
		default:
			// A policy-group name (fixed business group or custom group).
			// Existence is checked by the caller, which knows the groups;
			// here only the shape is validated.
			if !validGroupAction(r.Action) {
				return nil, errs.New(errs.CodeValidate, "rule %s: action %q must be PROXY, DIRECT, REJECT or a policy group name", r.ID, raw.Action)
			}
		}
		var verr error
		switch r.Type {
		case TypeDomainSuffix, TypeDomain:
			r.Value, verr = normalizeDomain(r.Value)
			if verr == nil && is3GPPDomain(r.Value) {
				verr = fmt.Errorf("3gppnetwork.org is managed automatically for VoLTE/IMS and cannot be customized")
			}
		case TypeDomainKeyword:
			r.Value, verr = normalizeKeyword(r.Value)
		case TypeIPCIDR, TypeIPCIDR6:
			r.Type, r.Value, verr = normalizeIP(r.Value)
		case TypeDSTPort:
			r.Value, verr = normalizePort(r.Value)
		default:
			verr = fmt.Errorf("type %q must be DOMAIN-SUFFIX, DOMAIN, DOMAIN-KEYWORD, IP-CIDR, IP-CIDR6 or DST-PORT", raw.Type)
		}
		if verr != nil {
			return nil, errs.New(errs.CodeValidate, "rule %s: %v", r.ID, verr)
		}
		sig := r.Type + "|" + r.Value
		if prevAction, ok := seenValue[sig]; ok {
			if prevAction == r.Action {
				continue // identical duplicate: keep the first one
			}
			return nil, errs.New(errs.CodeValidate, "conflicting rules for %s %q (%s vs %s)", r.Type, r.Value, prevAction, r.Action)
		}
		seenValue[sig] = r.Action
		out = append(out, r)
	}
	return out, nil
}

func validID(id string) bool {
	if len(id) < 4 || len(id) > 64 {
		return false
	}
	for _, c := range id {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '_', c == '-':
		default:
			return false
		}
	}
	return true
}

// normalizeAction upper-cases built-in actions and keeps policy-group
// names verbatim (group names are case-sensitive).
func normalizeAction(raw string) string {
	trimmed := strings.TrimSpace(raw)
	switch strings.ToUpper(trimmed) {
	case ActionProxy, ActionDirect, ActionReject:
		return strings.ToUpper(trimmed)
	}
	return trimmed
}

func validGroupAction(action string) bool {
	if action == "" || len([]rune(action)) > 64 {
		return false
	}
	if strings.ContainsAny(action, ",") || hasControl(action) {
		return false
	}
	return true
}

func hasControl(s string) bool {
	for _, r := range s {
		if r == '\n' || r == '\r' || unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func isASCII(s string) bool {
	for _, r := range s {
		if r > 127 {
			return false
		}
	}
	return true
}

func is3GPPDomain(v string) bool {
	v = strings.ToLower(strings.TrimPrefix(v, "+."))
	return v == "3gppnetwork.org" || strings.HasSuffix(v, ".3gppnetwork.org")
}

// normalizeDomain turns pasted URLs/hosts into a bare lowercase hostname.
func normalizeDomain(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "", fmt.Errorf("domain must not be empty")
	}
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		u, err := url.Parse(s)
		if err != nil || u.Hostname() == "" {
			return "", fmt.Errorf("invalid URL %q", raw)
		}
		s = u.Hostname()
	} else {
		if i := strings.IndexAny(s, "/?#"); i >= 0 {
			s = s[:i]
		}
		if host, _, err := net.SplitHostPort(s); err == nil {
			s = host
		} else if strings.Count(s, ":") == 1 {
			if i := strings.LastIndex(s, ":"); i > 0 {
				if _, perr := strconv.Atoi(s[i+1:]); perr == nil {
					s = s[:i]
				}
			}
		}
	}
	s = strings.TrimPrefix(s, "+.")
	s = strings.TrimPrefix(s, "*.")
	s = strings.TrimSuffix(s, ".")
	if s == "" {
		return "", fmt.Errorf("domain must not be empty")
	}
	if len(s) > 253 {
		return "", fmt.Errorf("domain is longer than 253 characters")
	}
	if !isASCII(s) {
		return "", fmt.Errorf("non-ASCII domains are not supported; use punycode (xn--...)")
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
		default:
			return "", fmt.Errorf("domain %q contains an invalid character %q", raw, r)
		}
	}
	labels := strings.Split(s, ".")
	for _, label := range labels {
		if label == "" {
			return "", fmt.Errorf("domain %q has an empty label", raw)
		}
		if len(label) > 63 {
			return "", fmt.Errorf("domain %q has a label longer than 63 characters", raw)
		}
		if strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return "", fmt.Errorf("domain %q has a label starting or ending with '-'", raw)
		}
	}
	return s, nil
}

func normalizeKeyword(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if len([]rune(s)) < 2 {
		return "", fmt.Errorf("keyword must be at least 2 characters")
	}
	if len(s) > 128 {
		return "", fmt.Errorf("keyword is longer than 128 characters")
	}
	if !isASCII(s) {
		return "", fmt.Errorf("non-ASCII keywords are not supported")
	}
	for _, r := range s {
		if r <= 32 || r == ',' || r == '"' || r == '\'' || r == '*' || r == '#' || r == '\\' {
			return "", fmt.Errorf("keyword %q contains an invalid character %q", raw, r)
		}
	}
	return s, nil
}

// normalizeIP accepts a single address or CIDR and returns the canonical type
// (IP-CIDR for IPv4, IP-CIDR6 for IPv6) plus a masked prefix string.
func normalizeIP(raw string) (string, string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", "", fmt.Errorf("IP or CIDR must not be empty")
	}
	if strings.Contains(s, "/") {
		pfx, err := netip.ParsePrefix(s)
		if err != nil {
			return "", "", fmt.Errorf("invalid CIDR %q: %v", raw, err)
		}
		if pfx.Addr().Is4In6() && pfx.Bits() >= 96 {
			pfx = netip.PrefixFrom(pfx.Addr().Unmap(), pfx.Bits()-96)
		}
		pfx = pfx.Masked()
		if pfx.Addr().Is4() {
			return TypeIPCIDR, pfx.String(), nil
		}
		return TypeIPCIDR6, pfx.String(), nil
	}
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return "", "", fmt.Errorf("invalid IP address %q: %v", raw, err)
	}
	addr = addr.Unmap()
	if addr.Is4() {
		return TypeIPCIDR, netip.PrefixFrom(addr, 32).String(), nil
	}
	return TypeIPCIDR6, netip.PrefixFrom(addr, 128).String(), nil
}

func normalizePort(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("port must not be empty")
	}
	parse := func(v string) (int, error) {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || n < 1 || n > 65535 {
			return 0, fmt.Errorf("port %q must be an integer in 1..65535", v)
		}
		return n, nil
	}
	if strings.Contains(s, "-") {
		parts := strings.Split(s, "-")
		if len(parts) != 2 {
			return "", fmt.Errorf("port range %q must look like 8000-8080", raw)
		}
		start, err := parse(parts[0])
		if err != nil {
			return "", err
		}
		end, err := parse(parts[1])
		if err != nil {
			return "", err
		}
		if start > end {
			return "", fmt.Errorf("port range %q has start > end", raw)
		}
		return strconv.Itoa(start) + "-" + strconv.Itoa(end), nil
	}
	n, err := parse(s)
	if err != nil {
		return "", err
	}
	return strconv.Itoa(n), nil
}

// RenderRules renders enabled rules as mihomo rules lines in file order.
// IP rules always carry no-resolve.
func RenderRules(rules []Rule) []string {
	out := make([]string, 0, len(rules))
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		line := r.Type + "," + r.Value + "," + r.Action
		if r.Type == TypeIPCIDR || r.Type == TypeIPCIDR6 {
			line += ",no-resolve"
		}
		out = append(out, line)
	}
	return out
}

// DNSPolicy returns the nameserver-policy entries derived from enabled
// DOMAIN-SUFFIX/DOMAIN rules. Earlier rules win on key collisions; warnings
// report skipped entries. proxyAAAAOff appends the AAAA filter to PROXY
// upstreams, mirroring the global dual-stack switch.
func DNSPolicy(rules []Rule, proxyAAAAOff bool) (map[string][]string, []string) {
	policy := map[string][]string{}
	var warnings []string
	for _, r := range rules {
		if !r.Enabled || r.Action == ActionReject {
			continue
		}
		var key string
		switch r.Type {
		case TypeDomainSuffix:
			key = "+." + r.Value
		case TypeDomain:
			key = r.Value
		default:
			continue
		}
		if is3GPPDomain(strings.TrimPrefix(key, "+.")) {
			warnings = append(warnings, fmt.Sprintf("rule %s: 3gppnetwork.org DNS is managed automatically; skipped", r.ID))
			continue
		}
		if _, exists := policy[key]; exists {
			warnings = append(warnings, fmt.Sprintf("rule %s: DNS policy for %s already set by an earlier rule; skipped", r.ID, key))
			continue
		}
		var servers []string
		if r.Action != ActionDirect {
			// PROXY and policy-group actions resolve via proxy upstreams.
			for _, s := range ProxyDNS {
				if proxyAAAAOff {
					s += AAAAFilter
				}
				servers = append(servers, s)
			}
		} else {
			servers = append(servers, DirectDNS...)
		}
		policy[key] = servers
	}
	return policy, warnings
}

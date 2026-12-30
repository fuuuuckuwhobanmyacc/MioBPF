// Package regionx is the direct-connect bypass region catalog and the persisted
// region selection for task #047 (multi-region bypass rule-sets).
//
// It is deliberately a leaf package: configx (merge-time injection), rulesx
// (download / auto-update) and cmd (CLI) all depend on it, and it depends only
// on paths/errs/fsx. That keeps the import graph acyclic — proc imports
// configx and rulesx imports proc, so configx must never import rulesx
// directly; the shared region vocabulary lives here instead.
package regionx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/paths"
)

const (
	// Schema versions the rules/region.json state file.
	Schema = 1

	// MaxBypassCIDRPolicyEntries is the authoritative cap of the core fork
	// (liuran001/mihomo v1.19.35-baka.1, common/ebpf/policy.go:18). The total
	// bypass-rule-set CIDR count compiled into the kernel BPF map must not
	// exceed it; going over makes core startup fail (transactional apply/revert,
	// never silent truncation). Measured preset sizes all fit (largest: ru
	// whitelist cidr ~30k = 46% of the cap).
	MaxBypassCIDRPolicyEntries = 65536
)

// Provider is one rule-set a region contributes to the merged config.
type Provider struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	Behavior string `json:"behavior"` // ipcidr | domain
}

const (
	geoipBase   = "https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/meta/geo/geoip/"
	geositeBase = "https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/meta/geo/geosite/"
	// rflBase is the RussiaFancyLists repository (owner Noktomezo), the ru-only
	// source confirmed for task #047 (upstream refreshes ~every 3h).
	rflBase = "https://raw.githubusercontent.com/Noktomezo/RussiaFancyLists/main/lists/"
)

// PresetRegions is the curated list confirmed for task #047. cn is the static
// default (bundled .mrs files, no merge-time injection). ru uses
// RussiaFancyLists instead of meta-rules-dat geoip, per the confirmed plan.
// eu is intentionally absent: geoip/geosite have no eu aggregate code, and the
// EU is not a "blocked region" for this feature.
var PresetRegions = []string{"cn", "ru", "ir", "mm", "tm", "by", "pk"}

var codeRe = regexp.MustCompile(`^[a-z]{2}$`)

// Normalize lowercases and trims a region code.
func Normalize(code string) string { return strings.ToLower(strings.TrimSpace(code)) }

// Validate accepts a preset code or any 2-letter ISO country code. The CLI is
// intentionally not limited to the presets (confirmed plan); an arbitrary code
// whose upstream geoip/geosite files do not exist simply fails the download, so
// `rules region set` rolls back without touching state.
func Validate(code string) (string, error) {
	c := Normalize(code)
	if !codeRe.MatchString(c) {
		return "", errs.New(errs.CodeUsage, "invalid region code %q (expected a 2-letter country code, e.g. cn, ru, jp)", code)
	}
	return c, nil
}

// IsPreset reports whether code is one of the curated preset regions.
func IsPreset(code string) bool {
	c := Normalize(code)
	for _, r := range PresetRegions {
		if r == c {
			return true
		}
	}
	return false
}

// Providers returns the rule-sets a region contributes to the merged config.
// Preset regions use curated sources; any other 2-letter code maps to
// meta-rules-dat geoip+geosite.
func Providers(code string) []Provider {
	c := Normalize(code)
	switch c {
	case "cn":
		return []Provider{
			{Name: "cn_ip", URL: geoipBase + "cn.mrs", Behavior: "ipcidr"},
			{Name: "cn_domain", URL: geositeBase + "cn.mrs", Behavior: "domain"},
		}
	case "ru":
		// RussiaFancyLists whitelist: cidr.mrs is the ipcidr set that fits the
		// 65,536 BPF cap (~30k entries measured); ipset.mrs (~141k) would NOT fit
		// and is deliberately not used for the bypass. domains.mrs and the
		// service prefer-direct.mrs are domain behavior and go through the rule
		// engine (DIRECT), not the BPF bypass map.
		return []Provider{
			{Name: "ru_whitelist_ip", URL: rflBase + "whitelist-mihomo/cidr.mrs", Behavior: "ipcidr"},
			{Name: "ru_whitelist_domain", URL: rflBase + "whitelist-mihomo/domains.mrs", Behavior: "domain"},
			{Name: "ru_prefer_direct", URL: rflBase + "service-mihomo/prefer-direct.mrs", Behavior: "domain"},
		}
	default:
		return []Provider{
			{Name: c + "_ip", URL: geoipBase + c + ".mrs", Behavior: "ipcidr"},
			{Name: c + "_domain", URL: geositeBase + c + ".mrs", Behavior: "domain"},
		}
	}
}

// IPProvider returns the ipcidr provider name a region feeds to
// listeners[].bypass-rule-set ("" when the region has no ipcidr set).
func IPProvider(code string) string {
	for _, p := range Providers(code) {
		if p.Behavior == "ipcidr" {
			return p.Name
		}
	}
	return ""
}

// Auto-update cycles. ru follows RussiaFancyLists' ~3h upstream refresh; every
// other region uses the default 24h cycle (confirmed plan: ru independent).
const (
	DefaultAutoUpdateInterval = 24 * time.Hour
	RuAutoUpdateInterval      = 3 * time.Hour
)

// AutoUpdateInterval returns the auto-update cycle for a region.
func AutoUpdateInterval(code string) time.Duration {
	if Normalize(code) == "ru" {
		return RuAutoUpdateInterval
	}
	return DefaultAutoUpdateInterval
}

// State is the persisted region selection (rules/region.json). A missing file
// means no region was ever selected and the static cn defaults stay in effect
// (zero behavior change on upgrade).
type State struct {
	Schema    int    `json:"schema"`
	Region    string `json:"region"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// LoadRegion returns the selected region code, or "" when no state file exists.
func LoadRegion(p paths.Paths) (string, error) {
	data, err := os.ReadFile(p.RulesRegionState())
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", errs.Wrap(errs.CodeInternal, err, "read rules/region.json")
	}
	var st State
	if err := json.Unmarshal(data, &st); err != nil {
		return "", errs.Wrap(errs.CodeCorrupt, err, "rules/region.json is corrupt")
	}
	return Normalize(st.Region), nil
}

// SaveRegion atomically writes the region selection.
func SaveRegion(p paths.Paths, code string) error {
	st := State{Schema: Schema, Region: Normalize(code), UpdatedAt: time.Now().UTC().Format(time.RFC3339)}
	if err := os.MkdirAll(filepath.Dir(p.RulesRegionState()), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return fsx.AtomicWriteFile(p.RulesRegionState(), data, 0o600)
}

// DNS upstreams per region. The static defaults in module/defaults/dns.yaml
// are cn-flavored (AliDNS/DNSPod); for any other region the direct-side DNS
// must not keep asking Chinese resolvers — node-domain bootstrap queries
// would travel in plaintext to 223.5.5.5/119.29.29.29, which is slow from
// overseas and may be blocked or hijacked in the very regions the bypass
// presets target. cn (and no selection) keeps the historical defaults so an
// upgrade never changes behavior for existing users.

// BootstrapDNS returns the plain-IP resolvers used for default-nameserver,
// proxy-server-nameserver and the core-stopped subscription fallback.
func BootstrapDNS(code string) []string {
	if Normalize(code) == "" || Normalize(code) == "cn" {
		return []string{"223.5.5.5", "119.29.29.29"}
	}
	return []string{"1.1.1.1", "8.8.8.8"}
}

// DirectDoH returns the DoH upstreams for domains routed DIRECT (region
// domain rule-sets and user direct rules). Overseas regions use
// Cloudflare/Google without the #PROXY suffix so local domains resolve to
// local CDN answers over a direct connection.
func DirectDoH(code string) []string {
	if Normalize(code) == "" || Normalize(code) == "cn" {
		return []string{"https://dns.alidns.com/dns-query", "https://doh.pub/dns-query"}
	}
	return []string{"https://cloudflare-dns.com/dns-query", "https://dns.google/dns-query"}
}

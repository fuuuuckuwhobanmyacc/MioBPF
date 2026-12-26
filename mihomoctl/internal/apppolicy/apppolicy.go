// Package apppolicy parses and resolves app-policy.conf
// ("<user-id>:<package> <mode>") into native eBPF UID lists.
package apppolicy

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

const (
	ModeProxy  = "proxy"
	ModeBypass = "bypass"
)

// Explicit app-policy modes. The old file format had no mode header and
// inferred whitelist from the presence of a proxy entry.
const (
	ModeOff       = "off"
	ModeBlacklist = "blacklist"
	ModeWhitelist = "whitelist"
)

type Entry struct {
	Line    int    `json:"line"`
	UserID  int    `json:"user_id"`
	Package string `json:"package"`
	Mode    string `json:"mode"`
}

var pkgRe = regexp.MustCompile(`^[A-Za-z0-9_]+(\.[A-Za-z0-9_]+)*$`)

type Policy struct {
	Entries      []Entry
	Mode         string // explicit value when ModeExplicit is true
	ModeExplicit bool
	// Schema is the declared "# app-policy-schema" version (task #022b).
	// 0 means the file declares no version: legacy schema 1. Values above
	// SchemaVersion are rejected by Parse and never guessed.
	Schema int
	// schemaSeen distinguishes an explicit "# app-policy-schema: 1" from a
	// missing directive (duplicate directives are parse errors).
	schemaSeen bool
}

type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string { return fmt.Sprintf("app-policy.conf line %d: %s", e.Line, e.Msg) }

func NormalizeMode(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "proxy", "allow", "include", "intercept", "tun":
		return ModeProxy, nil
	case "bypass", "direct", "exclude", "ignore":
		return ModeBypass, nil
	default:
		return "", fmt.Errorf("unknown mode %q (use proxy or bypass)", raw)
	}
}

func NormalizePolicyMode(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "off", "none", "disabled":
		return ModeOff, nil
	case "blacklist", "black":
		return ModeBlacklist, nil
	case "whitelist", "white":
		return ModeWhitelist, nil
	default:
		return "", fmt.Errorf("unknown app policy mode %q (use off, blacklist or whitelist)", raw)
	}
}

// EffectiveMode returns the explicit mode when present; otherwise it preserves
// the pre-v2 inference (any proxy row => whitelist, non-empty => blacklist,
// empty => off).
func EffectiveMode(p *Policy) string {
	if p.ModeExplicit {
		return p.Mode
	}
	if len(p.Entries) == 0 {
		return ModeOff
	}
	for _, e := range p.Entries {
		if e.Mode == ModeProxy {
			return ModeWhitelist
		}
	}
	return ModeBlacklist
}

var modeDirectiveRe = regexp.MustCompile(`(?i)^#\s*app-policy-mode\s*:\s*([a-z]+)\s*$`)

// schemaDirectiveRe is defined in migration.go (task #022b): the version
// directive "# app-policy-schema: N" that makes schema 2 self-declaring.

func ValidateKey(userID int, pkg string) error {
	if userID < 0 || userID > 21474 {
		return fmt.Errorf("invalid user id %d", userID)
	}
	if !pkgRe.MatchString(pkg) {
		return fmt.Errorf("invalid package name %q", pkg)
	}
	return nil
}

func ParseFile(path string) (*Policy, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &Policy{}, nil
		}
		return nil, err
	}
	return Parse(string(data))
}

func Parse(text string) (*Policy, error) {
	p := &Policy{}
	sc := bufio.NewScanner(strings.NewReader(text))
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := sc.Text()
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			if m := modeDirectiveRe.FindStringSubmatch(trimmed); m != nil {
				if p.ModeExplicit {
					return nil, &ParseError{Line: lineNo, Msg: "duplicate app-policy-mode directive"}
				}
				mode, err := NormalizePolicyMode(m[1])
				if err != nil {
					return nil, &ParseError{Line: lineNo, Msg: err.Error()}
				}
				p.Mode = mode
				p.ModeExplicit = true
			}
			// Task #022b: the version directive. A future schema (> SchemaVersion)
			// is rejected with an explicit error instead of being guessed; a
			// duplicate or non-positive value is a parse error.
			if m := schemaDirectiveRe.FindStringSubmatch(trimmed); m != nil {
				if p.schemaSeen {
					return nil, &ParseError{Line: lineNo, Msg: "duplicate app-policy-schema directive"}
				}
				n, cerr := strconv.Atoi(m[1])
				if cerr != nil || n <= 0 {
					return nil, &ParseError{Line: lineNo, Msg: "app-policy-schema must be a positive integer"}
				}
				if n > SchemaVersion {
					return nil, &ParseError{Line: lineNo, Msg: fmt.Sprintf("app-policy-schema %d is not supported (this mihomoctl understands schemas up to %d); refusing to parse, upgrade mihomoctl instead", n, SchemaVersion)}
				}
				p.Schema = n
				p.schemaSeen = true
			}
		}
		// Strip full-line and trailing comments.
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, &ParseError{Line: lineNo, Msg: `expected "<user-id>:<package> <mode>"`}
		}
		key := fields[0]
		ci := strings.Index(key, ":")
		if ci <= 0 || ci == len(key)-1 {
			return nil, &ParseError{Line: lineNo, Msg: `key must be "<user-id>:<package>"`}
		}
		uid, err := strconv.Atoi(key[:ci])
		if err != nil {
			return nil, &ParseError{Line: lineNo, Msg: "user id is not an integer"}
		}
		pkg := key[ci+1:]
		if err := ValidateKey(uid, pkg); err != nil {
			return nil, &ParseError{Line: lineNo, Msg: err.Error()}
		}
		mode, err := NormalizeMode(fields[1])
		if err != nil {
			return nil, &ParseError{Line: lineNo, Msg: err.Error()}
		}
		p.Entries = append(p.Entries, Entry{Line: lineNo, UserID: uid, Package: pkg, Mode: mode})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return p, nil
}

// knownSystemPackages covers bootstrap cases where package manager lookups are
// unavailable; values are Android appIds (UIDs for user 0 / singleton IDs).
var knownSystemPackages = map[string]int{
	"com.android.phone":               1001,
	"com.android.providers.telephony": 1001,
	"com.android.shell":               2000,
}

// CriticalSystemAIDs is the fixed platform-AID critical set for user 0
// (task #020, v3 stage 2). The blanket 0:9999 low-AID exclude range is
// replaced by this explicit set: these platform services stay direct by policy
// (system_server, telephony/radio, bluetooth, media, keystore, DRM-adjacent
// platform services, and the platform UIDs the device smoke tests cover),
// while the rest of 1:9999 follows the normal UID policy like any other UID.
var CriticalSystemAIDs = []uint32{1000, 1001, 1002, 1013, 1014, 1021, 1027, 1041, 1047, 1051}

// CriticalDRMOTASubstrings determines additional critical AIDs by what
// actually exists on the device: any user-0 package whose name contains one of
// these substrings (case-insensitive) and whose AID is a platform AID (<10000)
// contributes its AID to the critical set. This keeps DRM and OTA services on
// the direct path without pinning vendor-specific AIDs in source.
var CriticalDRMOTASubstrings = []string{"drm", "ota"}

// isCriticalDRMOTA reports whether a package name matches a DRM/OTA pattern.
func isCriticalDRMOTA(pkg string) bool {
	lower := strings.ToLower(pkg)
	for _, sub := range CriticalDRMOTASubstrings {
		if strings.Contains(lower, sub) {
			return true
		}
	}
	return false
}

type resolver struct {
	mu    sync.Mutex
	cache map[int]resolverCacheEntry
}

type resolverCacheEntry struct {
	stamp string
	pkgs  map[string]uint32
}

var defaultResolver = &resolver{cache: map[int]resolverCacheEntry{}}

// InvalidateResolver clears the in-process UID lookup cache. The daemon is
// long-lived, so callers must invalidate it after package-manager state changes
// (and userMap also refreshes automatically when packages.list changes).
func InvalidateResolver() {
	defaultResolver.mu.Lock()
	defaultResolver.cache = map[int]resolverCacheEntry{}
	defaultResolver.mu.Unlock()
}

// ResetResolverForTests is kept for older callers/tests.
func ResetResolverForTests() { InvalidateResolver() }

func packagesListPath() string {
	path := strings.TrimSpace(os.Getenv("MIHOMO_PACKAGES_LIST"))
	if path == "" {
		path = "/data/system/packages.list"
	}
	return path
}

func packagesListStamp() string {
	st, err := os.Stat(packagesListPath())
	if err != nil {
		return "missing"
	}
	return fmt.Sprintf("%d:%d", st.ModTime().UnixNano(), st.Size())
}

func (r *resolver) userMap(userID int) map[string]uint32 {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e, ok := r.cache[userID]; ok && e.stamp == packagesListStamp() {
		return e.pkgs
	}
	m := loadUserPackages(userID)
	r.cache[userID] = resolverCacheEntry{stamp: packagesListStamp(), pkgs: m}
	return m
}

// UserPackageUIDs returns the package→UID map for one Android user using the
// same sources as policy resolution (captured-pm hook, live `pm list`, then
// packages.list) plus the known-system fill, and reports whether any real
// source produced data. The diagnostic low-AID snapshot (task #023) reuses
// this so the snapshot and the policy resolver can never disagree about what
// is installed, and so a missing package manager is stated, not guessed.
func UserPackageUIDs(userID int) (map[string]uint32, bool) {
	return loadUserPackagesWithStatus(userID)
}

func loadUserPackages(userID int) map[string]uint32 {
	m, _ := loadUserPackagesWithStatus(userID)
	return m
}

// loadUserPackagesWithStatus is loadUserPackages plus a report of whether any
// real package source produced data. The knownSystemPackages fill below is not
// a source: a map containing only the fill means both the package manager and
// packages.list were unavailable. The diagnostic low-AID snapshot uses this so
// it can state degraded honestly instead of pretending the table is complete.
func loadUserPackagesWithStatus(userID int) (map[string]uint32, bool) {
	m := map[string]uint32{}
	available := false
	// Host-test hook: a directory of captured `pm list packages -U --user N` outputs.
	if dir := strings.TrimSpace(os.Getenv("MIHOMO_PM_DIR")); dir != "" {
		path := filepath.Join(dir, fmt.Sprintf("user-%d.txt", userID))
		if data, err := os.ReadFile(path); err == nil {
			parsePMList(string(data), m)
			available = true
		}
	} else {
		out, err := exec.Command("pm", "list", "packages", "-U", "--user", strconv.Itoa(userID)).Output()
		if err == nil {
			parsePMList(string(out), m)
			available = true
		}
		if _, serr := os.Stat(packagesListPath()); serr == nil {
			available = true
		}
	}
	if len(m) == 0 {
		parsePackagesList(userID, m)
	}
	// Fill known system packages only if the package manager did not list them.
	for pkg, appID := range knownSystemPackages {
		if _, ok := m[pkg]; !ok {
			uid := appID
			if userID > 0 && appID >= 10000 {
				uid = userID*100000 + appID
			}
			m[pkg] = uint32(uid)
		}
	}
	return m, available
}

func parsePMList(text string, out map[string]uint32) {
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "package:") {
			continue
		}
		rest := strings.TrimPrefix(line, "package:")
		fields := strings.Fields(rest)
		if len(fields) < 2 {
			continue
		}
		pkg := fields[0]
		for _, f := range fields[1:] {
			if strings.HasPrefix(f, "uid:") {
				if v, err := strconv.ParseUint(strings.TrimPrefix(f, "uid:"), 10, 32); err == nil {
					out[pkg] = uint32(v)
				}
			}
		}
	}
}

func parsePackagesList(userID int, out map[string]uint32) {
	path := packagesListPath()
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		appID, err := strconv.ParseUint(fields[1], 10, 32)
		if err != nil {
			continue
		}
		uid := appID
		if userID > 0 && appID >= 10000 {
			uid = uint64(userID)*100000 + appID
		}
		out[fields[0]] = uint32(uid)
	}
}

type ResolvedEntry struct {
	Entry
	UIDs      []uint32 `json:"uids,omitempty"`
	Resolved  bool     `json:"resolved"`
	Protected bool     `json:"protected,omitempty"`
}

// Layer values for EffectiveExclude attribution.
//
// Task #020 addendum: the telephony boundary and the controller overlay moved
// to package-name exclusion (exclude-package, resolved by the core), so they
// no longer contribute UID attribution here. The remaining UID layers are the
// platform critical set and user policy; the overlay layer still attributes
// exclude ranges (empty-whitelist / fixed range).
const (
	LayerCriticalAID = "critical_aid"
	LayerOverlay     = "overlay"
	LayerUserPolicy  = "user_policy"
	// LayerCircuitBreaker attributes the pre-stage-2 full-exclusion fallback
	// entries (uid 0 + the 0:9999 range) re-applied while the protection
	// circuit breaker is tripped (task #021, v3 stage 3).
	LayerCircuitBreaker = "circuit_breaker"
	// LayerTTLRescue attributes the temporary full-exclusion overlay re-applied
	// while the TTL rescue window is active (task #022a, v3 stage 3-2a).
	LayerTTLRescue = "ttl_rescue"
)

// EffectiveExclude is one entry of the effective exclude set with the layer
// that caused it and a human-readable reason. Kind is "uid" or "range".
type EffectiveExclude struct {
	Kind   string `json:"kind"`
	UID    uint32 `json:"uid"`
	Range  string `json:"range,omitempty"`
	Layer  string `json:"layer"`
	Reason string `json:"reason"`
}

type excludeSource struct {
	layer  string
	reason string
	rank   int
}

func sourceRank(layer string) int {
	switch layer {
	case LayerOverlay:
		return 4
	case LayerCriticalAID:
		return 3
	case LayerUserPolicy:
		return 1
	}
	return 0
}

// recordExcludeSource keeps the highest-ranked reason for an excluded UID so
// effective_excludes attribution is deterministic (overlay > dynamic > user).
func recordExcludeSource(m map[uint32]excludeSource, uid uint32, layer, reason string) {
	rank := sourceRank(layer)
	if cur, ok := m[uid]; ok && cur.rank >= rank {
		return
	}
	m[uid] = excludeSource{layer: layer, reason: reason, rank: rank}
}

// attributeExcludeRange maps an exclude range string to its layer and reason.
// Task #020 (v3 stage 2): the per-user low-AID ranges are gone; the only
// range this policy still generates is the empty-whitelist full-range, which
// belongs to the overlay layer.
func attributeExcludeRange(r string) (string, string) {
	if r == "0:4294967294" {
		return LayerOverlay, "empty whitelist: every valid UID is direct"
	}
	return LayerOverlay, "fixed exclude range"
}

func sortEffectiveExcludes(list []EffectiveExclude) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Kind != b.Kind {
			return a.Kind == "uid"
		}
		if a.Kind == "uid" {
			return a.UID < b.UID
		}
		return a.Range < b.Range
	})
}

type Resolution struct {
	Mode            string          `json:"mode"` // whitelist | blacklist | off
	Entries         []ResolvedEntry `json:"entries"`
	IncludeUID      []uint32        `json:"include_uid"`
	ExcludeUID      []uint32        `json:"exclude_uid"`
	ExcludeUIDRange []string        `json:"exclude_uid_range,omitempty"`
	// ExcludePackage is the telephony/controller safety boundary expressed as
	// package names (task #020 addendum). The core resolves these names to UIDs
	// at startup (local.exclude-package); mihomoctl no longer resolves them.
	ExcludePackage  []string                `json:"exclude_package,omitempty"`
	Unresolved      []string                `json:"unresolved,omitempty"`
	Warnings        []string                `json:"warnings,omitempty"`
	Applied         bool                    `json:"applied"`
	Effective       []EffectiveExclude      `json:"effective_excludes,omitempty"`
	DynamicQueries  []DynamicQueryTelemetry `json:"dynamic_queries,omitempty"`
	DynamicFallback bool                    `json:"dynamic_fallback,omitempty"`
	// BreakerReason is "circuit_breaker" when the full-exclusion fallback is
	// active (task #021). The committed snapshot carries it so status and the
	// diagnostic bundle can explain why uid 0 / 0:9999 are excluded again.
	BreakerReason string `json:"breaker_reason,omitempty"`
	// RescueReason is "ttl_rescue" when the TTL rescue overlay is active (task
	// #022a). Both reasons coexist when the breaker is tripped and a rescue
	// window is open; the snapshot records both so status/diagnose can explain
	// each one separately.
	RescueReason string `json:"rescue_reason,omitempty"`
}

// ProtectedPackages are always bypassed, independent of the editable policy.
// Task #020 addendum: they are projected as package names into
// local.exclude-package; the core resolves them to UIDs at startup. Packages
// not installed on the device are warned-and-skipped by the core (nothing to
// exclude).
//
// Task #019 overlay split: the overlay keeps ONLY the controller. The
// telephony packages (com.android.phone / com.android.providers.telephony /
// com.android.mms / com.android.messaging) are delegated to the dynamic
// telephony layer (role/service queries, backed by StaticPhoneFallbackPackages
// so the boundary is never fail-open). The root-tool overlays
// (com.topjohnwu.magisk / me.weishu.kernelsu / me.bmax.apatch) are no longer
// force-excluded: task #017 proved the fixed exclusion of the KSU manager
// (uid 10323) sent its GitHub update downloads direct, where they timed out.
var ProtectedPackages = []string{
	"com.miobpf.manager",
}

var protectedSet = func() map[string]bool {
	m := make(map[string]bool, len(ProtectedPackages))
	for _, p := range ProtectedPackages {
		m[p] = true
	}
	return m
}()

func IsProtectedPackage(pkg string) bool { return protectedSet[pkg] }

// Resolve maps each policy line to concrete Android UIDs for its user and
// assembles the mandatory telephony/controller boundary as package names
// (exclude-package, resolved by the core at startup). The boundary is
// independent of the user's mode and cannot be overridden by an editable
// entry (a row naming a boundary package is never projected into include-uid).
//
// Explicit v2 files use only the list selected by the current mode (the other
// list is retained as a dormant draft). Legacy files without an explicit mode
// header keep the pre-v2 inference and whitelist-bypass exception semantics.
func Resolve(p *Policy) (*Resolution, error) {
	mode := EffectiveMode(p)
	res := &Resolution{Mode: mode, Entries: []ResolvedEntry{}}
	includeSet := map[uint32]bool{}
	excludeSet := map[uint32]bool{}
	safetyNames := map[string]bool{}
	entryKeys := map[string]bool{}
	dupSeen := map[string]bool{}
	excludeSources := map[uint32]excludeSource{}

	listedUsers, err := listAndroidUserIDs()
	if err != nil {
		return nil, fmt.Errorf("resolve telephony safety users: %w", err)
	}
	userSet := map[int]bool{}
	for _, user := range listedUsers {
		userSet[user] = true
	}
	for _, e := range p.Entries {
		userSet[e.UserID] = true
	}
	users := make([]int, 0, len(userSet))
	for user := range userSet {
		users = append(users, user)
	}
	sort.Ints(users)

	packageMaps := make(map[int]map[string]uint32, len(users))
	for _, user := range users {
		packageMaps[user] = defaultResolver.userMap(user)
	}

	// Platform critical set (task #020, v3 stage 2): replaces the former
	// per-user low-AID range layer. The fixed critical AIDs of user 0 stay
	// direct by policy, plus DRM/OTA platform AIDs determined by what actually
	// exists on the device. Everything else in 1:9999 is no longer blanket
	// excluded; it follows the normal UID policy like any other UID. This is
	// expressed as explicit UIDs (no package-manager names needed for the fixed
	// set, cannot go stale after installs; DRM/OTA detection uses the resolved
	// package map).
	for _, aid := range CriticalSystemAIDs {
		uid := uint32(aid) // user 0: UID == AID
		excludeSet[uid] = true
		recordExcludeSource(excludeSources, uid, LayerCriticalAID, fmt.Sprintf("platform critical AID %d (user 0)", aid))
	}
	for pkg, uid := range packageMaps[0] {
		if uid%100000 >= 10000 || !isCriticalDRMOTA(pkg) {
			continue
		}
		excludeSet[uid] = true
		recordExcludeSource(excludeSources, uid, LayerCriticalAID, fmt.Sprintf("DRM/OTA platform AID %d (%s)", uid%100000, pkg))
	}

	// Telephony boundary (task #020 addendum): the dynamic role/service queries
	// and the static phone fallback produce package NAMES, projected into
	// local.exclude-package. The core resolves those names to UIDs at startup
	// (exclude wins over include, so the boundary holds even if an editable row
	// names a telephony package). mihomoctl no longer resolves these names to
	// UIDs, and a name that cannot be resolved is handled by the core (warn +
	// skip); the core aborts startup only when the package manager itself is
	// unavailable, which is fail-closed (never fail-open).
	dynamicByUser, fallbackByUser, dynQueries := collectDynamicSafetyPackages(listedUsers)
	res.DynamicQueries = dynQueries
	for _, user := range listedUsers {
		for _, dp := range dynamicByUser[user] {
			safetyNames[dp.Pkg] = true
		}
		if !fallbackByUser[user] {
			continue
		}
		res.DynamicFallback = true
		for _, pkg := range StaticPhoneFallbackPackages {
			safetyNames[pkg] = true
		}
	}

	// The fixed self-protection overlay (controller only since task #019) is
	// also a package-name layer projected into local.exclude-package.
	for _, pkg := range ProtectedPackages {
		safetyNames[pkg] = true
	}

	for _, e := range p.Entries {
		m := packageMaps[e.UserID]
		key := fmt.Sprintf("%d:%s", e.UserID, e.Package)
		signature := key + "|" + e.Mode
		// Protection is name-based (task #020 addendum): the controller overlay
		// and the telephony boundary (dynamic discovery + static fallback) are
		// excluded by the core via exclude-package. An editable row naming a
		// protected/safety package is never projected into include-uid, and its
		// UID is not projected into exclude-uid either (the core excludes it).
		re := ResolvedEntry{Entry: e, Protected: IsProtectedPackage(e.Package) || safetyNames[e.Package]}
		if entryKeys[signature] && !dupSeen[signature] {
			res.Warnings = append(res.Warnings, fmt.Sprintf("duplicate policy key %s (%s); keep only one entry", key, e.Mode))
			dupSeen[signature] = true
		}
		entryKeys[signature] = true
		if uid, ok := m[e.Package]; ok {
			re.UIDs = []uint32{uid}
			re.Resolved = true
			if !re.Protected {
				switch mode {
				case ModeWhitelist:
					if e.Mode == ModeProxy {
						includeSet[uid] = true
					} else if !p.ModeExplicit {
						// Legacy explicit whitelist used bypass rows as exceptions.
						excludeSet[uid] = true
						recordExcludeSource(excludeSources, uid, LayerUserPolicy, fmt.Sprintf("user policy: %s legacy whitelist exception", key))
					}
				case ModeBlacklist:
					if e.Mode == ModeBypass {
						excludeSet[uid] = true
						recordExcludeSource(excludeSources, uid, LayerUserPolicy, fmt.Sprintf("user policy: %s bypass entry", key))
					}
				}
			}
		} else {
			res.Unresolved = append(res.Unresolved, key)
			res.Warnings = append(res.Warnings, fmt.Sprintf("unresolved package %s (not installed or package manager unavailable); skipped", key))
		}
		res.Entries = append(res.Entries, re)
	}

	// Any whitelist that ends up with no effective include UID means "no app
	// is intercepted" (all valid UIDs are excluded). This uses the NetProxy
	// exclusion-range technique instead of capturing every app.
	if mode == ModeWhitelist && len(includeSet) == 0 {
		res.ExcludeUIDRange = []string{"0:4294967294"}
	} else {
		sort.Strings(res.ExcludeUIDRange)
	}

	// The safety boundary as package names (task #020 addendum): telephony
	// discovery/fallback + controller overlay, projected into exclude-package.
	for name := range safetyNames {
		res.ExcludePackage = append(res.ExcludePackage, name)
	}
	sort.Strings(res.ExcludePackage)
	for uid := range includeSet {
		res.IncludeUID = append(res.IncludeUID, uid)
	}
	for uid := range excludeSet {
		res.ExcludeUID = append(res.ExcludeUID, uid)
	}
	sort.Slice(res.IncludeUID, func(i, j int) bool { return res.IncludeUID[i] < res.IncludeUID[j] })
	sort.Slice(res.ExcludeUID, func(i, j int) bool { return res.ExcludeUID[i] < res.ExcludeUID[j] })

	// Effective excludes: attribute every final exclude UID/range to the layer
	// that put it there, so `status` and the diagnostic bundle can explain the
	// runtime set without re-running package queries.
	for _, r := range res.ExcludeUIDRange {
		layer, reason := attributeExcludeRange(r)
		res.Effective = append(res.Effective, EffectiveExclude{Kind: "range", Range: r, Layer: layer, Reason: reason})
	}
	for _, uid := range res.ExcludeUID {
		src, ok := excludeSources[uid]
		if !ok {
			// Defensive: every add site records a source; keep the boundary
			// explained even if a future path forgets.
			src = excludeSource{layer: LayerOverlay, reason: "safety exclusion", rank: sourceRank(LayerOverlay)}
		}
		res.Effective = append(res.Effective, EffectiveExclude{Kind: "uid", UID: uid, Layer: src.layer, Reason: src.reason})
	}
	sortEffectiveExcludes(res.Effective)
	return res, nil
}

// Apply injects the resolved UID lists into the merged config's ebpf listener.
// app-policy.conf is the single source of truth for app UID policy. The
// exclude-range mechanism is "0:4294967294" for an empty whitelist (no app
// captured).
//
// Task #020 (v3 stage 2): UID 0 is no longer force-excluded. Root-initiated
// traffic (ksud / su / KSU manager update downloads) follows the normal UID
// policy and reaches the proxy. The core's own connections are kept out of
// interception by its exclusive-cgroup self-bypass socket-cookie mechanism;
// mihomoctl processes are placed into the bypass cgroup by service.sh and
// mihomoctl itself (cgroupx).
func Apply(merged map[string]any, p *Policy) (*Resolution, error) {
	res, err := Resolve(p)
	if err != nil {
		return nil, err
	}
	listeners, _ := merged["listeners"].([]any)
	var ebpf map[string]any
	for _, l := range listeners {
		lm, ok := l.(map[string]any)
		if ok && fmt.Sprint(lm["type"]) == "ebpf" {
			ebpf = lm
			break
		}
	}
	if ebpf == nil {
		res.Warnings = append(res.Warnings, "no listeners[type=ebpf] found; app-policy.conf was not applied")
		return res, nil
	}
	local, _ := ebpf["local"].(map[string]any)
	if local == nil {
		local = map[string]any{}
		ebpf["local"] = local
	}
	// Android sends DNS queries from netd, whose UID is outside the app
	// include/exclude lists. respect_policy therefore loses DNS hijacking for
	// included apps too. Hijack DNS for every UID and keep redir-host: answers
	// are real public IPs, so the TCP/UDP UID policy below still lets excluded
	// apps bypass the proxy. Never pair hijack with fake-ip (the kernel forces
	// fake-ip destinations past the UID policy). Sniffing restores the domain
	// that redir-host loses for rule matching.
	local["dns-mode"] = "hijack"
	normalizeAppPolicyDNS(merged)
	if len(res.IncludeUID) > 0 {
		local["include-uid"] = uintList(res.IncludeUID)
	} else {
		delete(local, "include-uid")
	}
	exclude := append([]uint32{}, res.ExcludeUID...)
	sort.Slice(exclude, func(i, j int) bool { return exclude[i] < exclude[j] })
	res.ExcludeUID = exclude
	// exclude-uid / exclude-uid-range / exclude-package are written by the
	// shared sync so the circuit-breaker fallback (task #021) and Apply cannot
	// drift apart. The telephony/controller package-name boundary lives there
	// too (exclude wins over include in the core).
	syncEBPFExcludeFields(local, res)
	res.Applied = true
	return res, nil
}

// ebpfLocalMaps returns the local config map of every ebpf listener in merged
// (creating the local map when absent), so exclude fields can be synced
// without duplicating the listener walk.
func ebpfLocalMaps(merged map[string]any) []map[string]any {
	listeners, ok := merged["listeners"].([]any)
	if !ok {
		return nil
	}
	var out []map[string]any
	for _, item := range listeners {
		l, ok := item.(map[string]any)
		if !ok || l["type"] != "ebpf" {
			continue
		}
		local, _ := l["local"].(map[string]any)
		if local == nil {
			local = map[string]any{}
			l["local"] = local
		}
		out = append(out, local)
	}
	return out
}

// syncEBPFExcludeFields writes the resolution's exclude sets into an ebpf
// listener's local map. Empty sets delete the key so a degraded resolution can
// never leave a stale exclusion behind.
func syncEBPFExcludeFields(local map[string]any, res *Resolution) {
	if len(res.ExcludeUID) > 0 {
		local["exclude-uid"] = uintList(res.ExcludeUID)
	} else {
		delete(local, "exclude-uid")
	}
	if len(res.ExcludeUIDRange) > 0 {
		local["exclude-uid-range"] = stringList(res.ExcludeUIDRange)
	} else {
		delete(local, "exclude-uid-range")
	}
	// Task #020 addendum: the telephony/controller boundary as package names.
	// The core resolves these to UIDs at startup (exclude wins over include), so
	// the boundary holds regardless of editable rows. Android-only field; the
	// config is only ever validated/started on Android.
	if len(res.ExcludePackage) > 0 {
		local["exclude-package"] = stringList(res.ExcludePackage)
	} else {
		delete(local, "exclude-package")
	}
}

// ApplyCircuitBreakerFallback re-applies the pre-stage-2 full-exclusion set on
// top of an already resolved policy (task #021, v3 stage 3). The old set
// excluded uid 0 and the blanket 0:9999 platform range; its telephony/controller
// safety UIDs are covered equivalently by the package-name boundary, which is
// kept. The fallback restores uid 0 + the 0:9999 range, keeps any include-uid
// list (exclude wins over include in the core), attributes the added entries to
// the circuit_breaker layer and marks the resolution so the committed snapshot
// records why the fallback is active. Idempotent: applying it twice changes
// nothing.
func ApplyCircuitBreakerFallback(res *Resolution, merged map[string]any) {
	if res == nil {
		return
	}
	applyFullExclusion(res, merged, LayerCircuitBreaker,
		"circuit breaker fallback: uid 0 direct (pre-stage-2 full exclusion)",
		"circuit breaker fallback: platform AIDs below 10000 direct (pre-stage-2 full exclusion)")
	res.BreakerReason = "circuit_breaker"
}

// ApplyTTLRescueFallback applies the same full-exclusion overlay while the TTL
// rescue window is active (task #022a, v3 stage 3-2a): uid 0 + the 0:9999 range
// on top of the critical set, package-name boundary kept, entries attributed
// to the ttl_rescue layer, rescue_reason marked on the resolution so the
// committed snapshot records why the overlay is back. When the circuit breaker
// is tripped as well, both reasons are recorded and the overlay is applied
// exactly once (the first overlay's entries win attribution; this call is
// idempotent on top of it). Idempotent: applying it twice changes nothing.
func ApplyTTLRescueFallback(res *Resolution, merged map[string]any) {
	if res == nil {
		return
	}
	applyFullExclusion(res, merged, LayerTTLRescue,
		"ttl rescue overlay: uid 0 direct (temporary full exclusion)",
		"ttl rescue overlay: platform AIDs below 10000 direct (temporary full exclusion)")
	res.RescueReason = "ttl_rescue"
}

// applyFullExclusion re-applies the pre-stage-2 full-exclusion set (uid 0 +
// the 0:9999 range) on top of an already resolved policy, attributing the
// added entries to layer with the given reasons and syncing the ebpf listener
// exclude fields. Entries already present are never duplicated, so the breaker
// and rescue overlays compose without drifting.
func applyFullExclusion(res *Resolution, merged map[string]any, layer, uidReason, rangeReason string) {
	if !hasUID(res.ExcludeUID, 0) {
		res.ExcludeUID = append(res.ExcludeUID, 0)
		sort.Slice(res.ExcludeUID, func(i, j int) bool { return res.ExcludeUID[i] < res.ExcludeUID[j] })
		res.Effective = append(res.Effective, EffectiveExclude{
			Kind: "uid", UID: 0, Layer: layer, Reason: uidReason,
		})
	}
	if !hasRange(res.ExcludeUIDRange, "0:9999") {
		res.ExcludeUIDRange = append(res.ExcludeUIDRange, "0:9999")
		sort.Strings(res.ExcludeUIDRange)
		res.Effective = append(res.Effective, EffectiveExclude{
			Kind: "range", Range: "0:9999", Layer: layer, Reason: rangeReason,
		})
	}
	sortEffectiveExcludes(res.Effective)
	for _, local := range ebpfLocalMaps(merged) {
		syncEBPFExcludeFields(local, res)
	}
}

func hasUID(list []uint32, uid uint32) bool {
	for _, v := range list {
		if v == uid {
			return true
		}
	}
	return false
}

func hasRange(list []string, r string) bool {
	for _, v := range list {
		if v == r {
			return true
		}
	}
	return false
}

// normalizeAppPolicyDNS keeps app-policy usable on every path (fresh install,
// init migration and direct apps apply): emulated fake-IP is incompatible with
// per-app exclude rules, and redir-host needs the sniffer to restore domains.
func normalizeAppPolicyDNS(merged map[string]any) {
	dns, _ := merged["dns"].(map[string]any)
	if dns == nil {
		dns = map[string]any{}
		merged["dns"] = dns
	}
	dns["enhanced-mode"] = "redir-host"
	for _, key := range []string{"fake-ip-range", "fake-ip-range6", "fake-ip-filter-mode", "fake-ip-filter"} {
		delete(dns, key)
	}

	sniffer, _ := merged["sniffer"].(map[string]any)
	if sniffer == nil {
		sniffer = map[string]any{}
		merged["sniffer"] = sniffer
	}
	sniffer["enable"] = true
	sniffer["force-dns-mapping"] = true
	sniffer["parse-pure-ip"] = true
	sniffer["override-destination"] = true
	sniff, _ := sniffer["sniff"].(map[string]any)
	if sniff == nil {
		sniff = map[string]any{}
		sniffer["sniff"] = sniff
	}
	for _, protocol := range []struct {
		name  string
		ports []any
	}{
		{"HTTP", []any{"80", "8080-8880"}},
		{"TLS", []any{"443", "8443"}},
		{"QUIC", []any{"443", "8443"}},
	} {
		config, _ := sniff[protocol.name].(map[string]any)
		if config == nil {
			config = map[string]any{}
			sniff[protocol.name] = config
		}
		ports, hasPorts := config["ports"].([]any)
		if !hasPorts || len(ports) == 0 {
			config["ports"] = append([]any{}, protocol.ports...)
		}
		config["override-destination"] = true
	}
}

func uintList(in []uint32) []any {
	out := make([]any, len(in))
	for i, v := range in {
		out[i] = int(v)
	}
	return out
}

func stringList(in []string) []any {
	out := make([]any, len(in))
	for i, v := range in {
		out[i] = v
	}
	return out
}

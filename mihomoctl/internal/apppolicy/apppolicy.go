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

func loadUserPackages(userID int) map[string]uint32 {
	m := map[string]uint32{}
	// Host-test hook: a directory of captured `pm list packages -U --user N` outputs.
	if dir := strings.TrimSpace(os.Getenv("MIHOMO_PM_DIR")); dir != "" {
		path := filepath.Join(dir, fmt.Sprintf("user-%d.txt", userID))
		if data, err := os.ReadFile(path); err == nil {
			parsePMList(string(data), m)
		}
	} else {
		out, err := exec.Command("pm", "list", "packages", "-U", "--user", strconv.Itoa(userID)).Output()
		if err == nil {
			parsePMList(string(out), m)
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
	return m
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
const (
	LayerLowAID           = "low_aid"
	LayerDynamicTelephony = "dynamic_telephony"
	LayerOverlay          = "overlay"
	LayerUserPolicy       = "user_policy"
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
		return 3
	case LayerDynamicTelephony:
		return 2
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
func attributeExcludeRange(r string) (string, string) {
	if r == "0:4294967294" {
		return LayerOverlay, "empty whitelist: every valid UID is direct"
	}
	if parts := strings.SplitN(r, ":", 2); len(parts) == 2 {
		base, err1 := strconv.ParseUint(parts[0], 10, 64)
		top, err2 := strconv.ParseUint(parts[1], 10, 64)
		if err1 == nil && err2 == nil && top == base+9999 && base%100000 == 0 {
			return LayerLowAID, fmt.Sprintf("platform AIDs (< 10000) of user %d are always direct", base/100000)
		}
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
	Mode            string                  `json:"mode"` // whitelist | blacklist | off
	Entries         []ResolvedEntry         `json:"entries"`
	IncludeUID      []uint32                `json:"include_uid"`
	ExcludeUID      []uint32                `json:"exclude_uid"`
	ExcludeUIDRange []string                `json:"exclude_uid_range,omitempty"`
	SafetyUIDs      []uint32                `json:"safety_uids,omitempty"`
	SafetyPackages  []string                `json:"safety_packages,omitempty"`
	Unresolved      []string                `json:"unresolved,omitempty"`
	Warnings        []string                `json:"warnings,omitempty"`
	Applied         bool                    `json:"applied"`
	Effective       []EffectiveExclude      `json:"effective_excludes,omitempty"`
	DynamicQueries  []DynamicQueryTelemetry `json:"dynamic_queries,omitempty"`
	DynamicFallback bool                    `json:"dynamic_fallback,omitempty"`
}

// ProtectedPackages are always bypassed, independent of the editable policy.
// They are resolved for user 0 and for every user referenced by the policy;
// packages not installed for a user are skipped silently (unlike user-authored
// entries, which produce unresolved warnings).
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
// applies the mandatory telephony safety boundary. The boundary is independent
// of the user's mode and cannot be overridden by an editable entry.
//
// Explicit v2 files use only the list selected by the current mode (the other
// list is retained as a dormant draft). Legacy files without an explicit mode
// header keep the pre-v2 inference and whitelist-bypass exception semantics.
func Resolve(p *Policy) (*Resolution, error) {
	mode := EffectiveMode(p)
	res := &Resolution{Mode: mode, Entries: []ResolvedEntry{}}
	includeSet := map[uint32]bool{}
	excludeSet := map[uint32]bool{}
	safetyUIDs := map[uint32]bool{}
	safetyPackages := map[string]bool{}
	entryKeys := map[string]bool{}
	anyKeys := map[string]bool{}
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

	// Telephony safety, layer 1: every platform AID (appId < 10000) of every
	// existing Android user is always direct. This is expressed as ranges so
	// it needs no package-manager names and cannot go stale after installs.
	for _, user := range users {
		r, _, _ := lowAppIDRange(user)
		res.ExcludeUIDRange = append(res.ExcludeUIDRange, r)
	}

	// Telephony safety, layer 2: only Android's standard role registrations and
	// the standard IMS / carrier service declarations are queried. A failed,
	// timed-out, or wholly empty dynamic result degrades to the minimal static
	// phone fallback (StaticPhoneFallbackPackages) instead of aborting: the
	// boundary is never fail-open (task #019). A dynamic package that cannot be
	// resolved to a UID still fails closed, because that means the package
	// manager data itself is broken.
	dynamicByUser, fallbackByUser, dynQueries := collectDynamicSafetyPackages(listedUsers)
	res.DynamicQueries = dynQueries
	for _, user := range listedUsers {
		for _, dp := range dynamicByUser[user] {
			uid, ok := packageMaps[user][dp.Pkg]
			if !ok {
				return nil, fmt.Errorf("telephony safety package %d:%s could not be resolved to a UID", user, dp.Pkg)
			}
			safetyUIDs[uid] = true
			safetyPackages[dp.Pkg] = true
			recordExcludeSource(excludeSources, uid, LayerDynamicTelephony, fmt.Sprintf("dynamic telephony: %s via %s", dp.Pkg, dp.Origin))
		}
		if !fallbackByUser[user] {
			continue
		}
		res.DynamicFallback = true
		for _, pkg := range StaticPhoneFallbackPackages {
			uid, ok := packageMaps[user][pkg]
			if !ok {
				continue // not installed for this user; nothing to pin
			}
			safetyUIDs[uid] = true
			safetyPackages[pkg] = true
			recordExcludeSource(excludeSources, uid, LayerDynamicTelephony, fmt.Sprintf("static phone fallback: %s (dynamic query failed or returned empty)", pkg))
		}
	}

	// The fixed self-protection overlay is a package-name layer; after the task
	// #019 split it contains only the controller.
	for _, user := range users {
		for _, pkg := range ProtectedPackages {
			if uid, ok := packageMaps[user][pkg]; ok {
				safetyUIDs[uid] = true
				safetyPackages[pkg] = true
				recordExcludeSource(excludeSources, uid, LayerOverlay, "protected overlay: "+pkg)
			}
		}
	}

	for _, e := range p.Entries {
		m := packageMaps[e.UserID]
		key := fmt.Sprintf("%d:%s", e.UserID, e.Package)
		signature := key + "|" + e.Mode
		re := ResolvedEntry{Entry: e, Protected: IsProtectedPackage(e.Package)}
		if entryKeys[signature] && !dupSeen[signature] {
			res.Warnings = append(res.Warnings, fmt.Sprintf("duplicate policy key %s (%s); keep only one entry", key, e.Mode))
			dupSeen[signature] = true
		}
		entryKeys[signature] = true
		anyKeys[key] = true
		if uid, ok := m[e.Package]; ok {
			re.UIDs = []uint32{uid}
			re.Resolved = true
			if safetyUIDs[uid] {
				re.Protected = true
			}
			if re.Protected {
				excludeSet[uid] = true // never let an editable entry include a safety/protected UID
			} else {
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

	for uid := range safetyUIDs {
		excludeSet[uid] = true
	}
	for _, user := range users {
		for _, pkg := range ProtectedPackages {
			uid, ok := packageMaps[user][pkg]
			if !ok {
				continue
			}
			excludeSet[uid] = true
			key := fmt.Sprintf("%d:%s", user, pkg)
			if anyKeys[key] {
				continue
			}
			res.Entries = append(res.Entries, ResolvedEntry{
				Entry:     Entry{UserID: user, Package: pkg, Mode: ModeBypass},
				UIDs:      []uint32{uid},
				Resolved:  true,
				Protected: true,
			})
		}
	}

	// Any whitelist that ends up with no effective include UID means "no app
	// is intercepted" (all valid UIDs are excluded). This uses the NetProxy
	// exclusion-range technique instead of capturing every app.
	if mode == ModeWhitelist && len(includeSet) == 0 {
		res.ExcludeUIDRange = []string{"0:4294967294"}
	} else {
		sort.Strings(res.ExcludeUIDRange)
	}

	for _, user := range users {
		for pkg, uid := range packageMaps[user] {
			if uid%100000 < 10000 || safetyUIDs[uid] {
				safetyPackages[pkg] = true
			}
		}
	}
	for uid := range safetyUIDs {
		res.SafetyUIDs = append(res.SafetyUIDs, uid)
	}
	for pkg := range safetyPackages {
		res.SafetyPackages = append(res.SafetyPackages, pkg)
	}
	for uid := range includeSet {
		res.IncludeUID = append(res.IncludeUID, uid)
	}
	for uid := range excludeSet {
		res.ExcludeUID = append(res.ExcludeUID, uid)
	}
	sort.Slice(res.SafetyUIDs, func(i, j int) bool { return res.SafetyUIDs[i] < res.SafetyUIDs[j] })
	sort.Strings(res.SafetyPackages)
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

// RootEffective appends the uid-0 overlay entry (the same one Apply injects
// into exclude-uid) to an effective-exclude list and re-sorts, so callers that
// work from a bare Resolution still explain the full runtime set.
func RootEffective(list []EffectiveExclude) []EffectiveExclude {
	out := append([]EffectiveExclude{}, list...)
	for _, e := range out {
		if e.Kind == "uid" && e.UID == 0 {
			return out
		}
	}
	out = append(out, EffectiveExclude{
		Kind: "uid", UID: 0, Layer: LayerOverlay,
		Reason: "root uid escape for direct CLI/daemon fetches (no SO_MARK bypass in the fixed fork)",
	})
	sortEffectiveExcludes(out)
	return out
}

// Apply injects the resolved UID lists into the merged config's ebpf listener.
// app-policy.conf is the single source of truth for app UID policy. The two
// exclude-range mechanisms are:
//   - the mandatory low-appId range for every user (platform AID safety), and
//   - "0:4294967294" for an empty whitelist (no app captured).
//
// UID 0 is always added to exclude-uid: the fixed mihomo fork has no SO_MARK
// bypass, so this lets mihomoctl's direct subscription fetches escape the
// cgroup hook instead of being routed through the currently selected node.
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
	hasRoot := false
	for _, uid := range exclude {
		if uid == 0 {
			hasRoot = true
			break
		}
	}
	if !hasRoot {
		exclude = append(exclude, 0)
	}
	sort.Slice(exclude, func(i, j int) bool { return exclude[i] < exclude[j] })
	res.ExcludeUID = exclude
	if len(exclude) > 0 {
		local["exclude-uid"] = uintList(exclude)
	}
	if len(res.ExcludeUIDRange) > 0 {
		local["exclude-uid-range"] = stringList(res.ExcludeUIDRange)
	} else {
		delete(local, "exclude-uid-range")
	}
	res.Applied = true
	res.Effective = RootEffective(res.Effective)
	return res, nil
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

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

type Entry struct {
	Line    int    `json:"line"`
	UserID  int    `json:"user_id"`
	Package string `json:"package"`
	Mode    string `json:"mode"`
}

var pkgRe = regexp.MustCompile(`^[A-Za-z0-9_]+(\.[A-Za-z0-9_]+)*$`)

type Policy struct {
	Entries []Entry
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
	cache map[int]map[string]uint32 // user -> package -> uid
}

var defaultResolver = &resolver{cache: map[int]map[string]uint32{}}

// ResetResolverForTests clears the in-process UID lookup cache.
func ResetResolverForTests() {
	defaultResolver.mu.Lock()
	defaultResolver.cache = map[int]map[string]uint32{}
	defaultResolver.mu.Unlock()
}

func (r *resolver) userMap(userID int) map[string]uint32 {
	r.mu.Lock()
	defer r.mu.Unlock()
	if m, ok := r.cache[userID]; ok {
		return m
	}
	m := loadUserPackages(userID)
	r.cache[userID] = m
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
	path := strings.TrimSpace(os.Getenv("MIHOMO_PACKAGES_LIST"))
	if path == "" {
		path = "/data/system/packages.list"
	}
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
	UIDs     []uint32 `json:"uids,omitempty"`
	Resolved bool     `json:"resolved"`
}

type Resolution struct {
	Mode       string          `json:"mode"` // whitelist | blacklist | empty
	Entries    []ResolvedEntry `json:"entries"`
	IncludeUID []uint32        `json:"include_uid"`
	ExcludeUID []uint32        `json:"exclude_uid"`
	Unresolved []string        `json:"unresolved,omitempty"`
	Warnings   []string        `json:"warnings,omitempty"`
	Applied    bool            `json:"applied"`
}

// Resolve maps each policy line to concrete Android UIDs for its user.
func Resolve(p *Policy) *Resolution {
	res := &Resolution{Entries: []ResolvedEntry{}}
	includeSet := map[uint32]bool{}
	excludeSet := map[uint32]bool{}
	hasProxy := false
	for _, e := range p.Entries {
		if e.Mode == ModeProxy {
			hasProxy = true
		}
		m := defaultResolver.userMap(e.UserID)
		re := ResolvedEntry{Entry: e}
		if uid, ok := m[e.Package]; ok {
			re.UIDs = []uint32{uid}
			re.Resolved = true
			if e.Mode == ModeProxy {
				includeSet[uid] = true
			} else {
				excludeSet[uid] = true
			}
		} else {
			res.Unresolved = append(res.Unresolved, fmt.Sprintf("%d:%s", e.UserID, e.Package))
			res.Warnings = append(res.Warnings, fmt.Sprintf("unresolved package %d:%s (not installed or package manager unavailable); skipped", e.UserID, e.Package))
		}
		res.Entries = append(res.Entries, re)
	}
	if len(p.Entries) == 0 {
		res.Mode = "empty"
		return res
	}
	if hasProxy {
		res.Mode = "whitelist"
	} else {
		res.Mode = "blacklist"
	}
	for uid := range includeSet {
		res.IncludeUID = append(res.IncludeUID, uid)
	}
	for uid := range excludeSet {
		res.ExcludeUID = append(res.ExcludeUID, uid)
	}
	sort.Slice(res.IncludeUID, func(i, j int) bool { return res.IncludeUID[i] < res.IncludeUID[j] })
	sort.Slice(res.ExcludeUID, func(i, j int) bool { return res.ExcludeUID[i] < res.ExcludeUID[j] })
	return res
}

// Apply injects the resolved UID lists into the merged config's ebpf listener.
// app-policy.conf is the single source of truth for app UID policy. UID 0 is
// always added to exclude-uid: the fixed mihomo fork has no SO_MARK bypass, so
// this is what lets mihomoctl's direct subscription fetches escape the cgroup
// hook instead of being routed through the currently selected PROXY node.
func Apply(merged map[string]any, p *Policy) (*Resolution, error) {
	res := Resolve(p)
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
	res.Applied = true
	return res, nil
}

func uintList(in []uint32) []any {
	out := make([]any, len(in))
	for i, v := range in {
		out[i] = int(v)
	}
	return out
}

package apppolicy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The telephony safety boundary intentionally discovers participants through
// Android's standard registration points instead of a vendor package list.
// These are the only role/service names the boundary depends on.
var telephonyRoles = []string{
	"android.app.role.DIALER",
	"android.app.role.SMS",
}

var telephonyServices = []string{
	"android.telephony.ims.ImsService",
	"android.service.carrier.CarrierService",
}

// StaticPhoneFallbackPackages is the minimal telephony safety net used when the
// dynamic role/service queries fail, time out, or return nothing at all
// (task #019). The boundary is never fail-open: a degraded static boundary is
// strictly safer than an unknown one. Packages not installed for a user are
// skipped silently, like the overlay loop.
var StaticPhoneFallbackPackages = []string{
	"com.android.phone",
	"com.android.providers.telephony",
	"com.android.mms",
	"com.android.messaging",
}

// DynamicQueryTelemetry records one dynamic safety query attempt with its
// duration and failure classification, for exclude_snapshot.json diagnostics.
type DynamicQueryTelemetry struct {
	User       int    `json:"user"`
	Kind       string `json:"kind"` // role | service
	Name       string `json:"name"` // DIALER | SMS | ImsService | CarrierService
	DurationMS int64  `json:"duration_ms"`
	OK         bool   `json:"ok"`
	ErrorCode  string `json:"error_code,omitempty"` // timeout | command | parse
	Error      string `json:"error,omitempty"`
	Packages   int    `json:"packages"`
}

// DynamicPkg is a dynamically discovered telephony participant together with
// the query that discovered it (e.g. "role DIALER", "service ImsService").
type DynamicPkg struct {
	Pkg    string
	Origin string
}

// queryFailure classifies a dynamic query failure for telemetry error codes.
type queryFailure struct {
	code string
	err  error
}

func (q *queryFailure) Error() string { return q.err.Error() }
func (q *queryFailure) Unwrap() error { return q.err }

func classifySystemCommandError(err error) string {
	if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "timed out") {
		return "timeout"
	}
	return "command"
}

// queryErrorCode maps a query error to its telemetry code.
func queryErrorCode(err error) string {
	var qf *queryFailure
	if errors.As(err, &qf) && qf.code != "" {
		return qf.code
	}
	if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "timed out") {
		return "timeout"
	}
	return "command"
}

var (
	androidUserInfoRe    = regexp.MustCompile(`UserInfo\{(\d+):`)
	serviceCountHeaderRe = regexp.MustCompile(`^\s*(\d+)\s+services?\s+found:\s*$`)
	serviceBlockRe       = regexp.MustCompile(`^\s*Service #(\d+):\s*$`)
	serviceAttributeRe   = regexp.MustCompile(`^\s+priority=-?\d+(?:\s+[A-Za-z][A-Za-z0-9_.-]*=\S+)*\s*$`)
	serviceComponentRe   = regexp.MustCompile(`^\s*([A-Za-z0-9_.]+)/(\S+)\s*$`)
	userFixtureRe        = regexp.MustCompile(`^user-(\d+)\.txt$`)
)

const safetyCommandTimeout = 8 * time.Second

func safetyFixtureDir() string {
	if dir := strings.TrimSpace(os.Getenv("MIHOMO_SAFETY_DIR")); dir != "" {
		return dir
	}
	return strings.TrimSpace(os.Getenv("MIHOMO_PM_DIR"))
}

func readSafetyFixture(name string) (string, bool) {
	dir := safetyFixtureDir()
	if dir == "" {
		return "", false
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		// Tests usually only need package-name fixtures; a missing
		// role/service fixture means a valid empty result.
		return "", true
	}
	return string(data), true
}

func systemCommand(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), safetyCommandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return "", fmt.Errorf("%s %s timed out", name, strings.Join(args, " "))
	}
	if err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			return "", fmt.Errorf("%s %s: %v: %s", name, strings.Join(args, " "), err, detail)
		}
		return "", fmt.Errorf("%s %s: %v", name, strings.Join(args, " "), err)
	}
	if detail := strings.TrimSpace(stderr.String()); detail != "" {
		return "", fmt.Errorf("%s %s: unexpected stderr: %s", name, strings.Join(args, " "), detail)
	}
	return stdout.String(), nil
}

// listAndroidUserIDs returns every existing Android user. The safety UID
// ranges need this because a secondary user's system UIDs are offset by
// userId * 100000.
func listAndroidUserIDs() ([]int, error) {
	if raw := strings.TrimSpace(os.Getenv("MIHOMO_USER_IDS")); raw != "" {
		idSet := map[int]bool{}
		for _, field := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
			id, err := strconv.Atoi(strings.TrimSpace(field))
			if err != nil || id < 0 {
				return nil, fmt.Errorf("invalid MIHOMO_USER_IDS entry %q", field)
			}
			idSet[id] = true
		}
		ids := make([]int, 0, len(idSet))
		for id := range idSet {
			ids = append(ids, id)
		}
		sort.Ints(ids)
		return ids, nil
	}
	if dir := strings.TrimSpace(os.Getenv("MIHOMO_PM_DIR")); dir != "" {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, fmt.Errorf("read user fixtures: %w", err)
		}
		idSet := map[int]bool{}
		for _, entry := range entries {
			if m := userFixtureRe.FindStringSubmatch(entry.Name()); m != nil {
				id, err := strconv.Atoi(m[1])
				if err == nil {
					idSet[id] = true
				}
			}
		}
		if len(idSet) == 0 {
			return nil, fmt.Errorf("no user-<id>.txt fixtures in %s", dir)
		}
		ids := make([]int, 0, len(idSet))
		for id := range idSet {
			ids = append(ids, id)
		}
		sort.Ints(ids)
		return ids, nil
	}
	out, err := systemCommand("pm", "list", "users")
	if err != nil {
		return nil, fmt.Errorf("list Android users: %w", err)
	}
	idSet := map[int]bool{}
	for _, m := range androidUserInfoRe.FindAllStringSubmatch(out, -1) {
		id, err := strconv.Atoi(m[1])
		if err == nil {
			idSet[id] = true
		}
	}
	if len(idSet) == 0 {
		return nil, fmt.Errorf("pm list users returned no user records")
	}
	ids := make([]int, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids, nil
}

func roleShortName(role string) string {
	if i := strings.LastIndexByte(role, '.'); i >= 0 {
		return role[i+1:]
	}
	return role
}

func queryRoleHolders(userID int, role string) ([]string, error) {
	var out string
	if fixture, ok := readSafetyFixture(fmt.Sprintf("role-%d-%s.txt", userID, roleShortName(role))); ok {
		out = fixture
	} else {
		var err error
		out, err = systemCommand("cmd", "role", "get-role-holders", "--user", strconv.Itoa(userID), role)
		if err != nil {
			return nil, &queryFailure{code: classifySystemCommandError(err), err: fmt.Errorf("query role %s for user %d: %w", role, userID, err)}
		}
	}
	names, err := parseRoleHolders(out)
	if err != nil {
		return nil, &queryFailure{code: "parse", err: fmt.Errorf("query role %s for user %d: %w", role, userID, err)}
	}
	return names, nil
}

func parseRoleHolders(out string) ([]string, error) {
	seen := map[string]bool{}
	var result []string
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" {
			continue
		}
		if !pkgRe.MatchString(line) {
			return nil, fmt.Errorf("unexpected role holder output line %q", line)
		}
		if !seen[line] {
			seen[line] = true
			result = append(result, line)
		}
	}
	return result, nil
}

func queryServicePackages(userID int, action string) ([]string, error) {
	var out string
	if fixture, ok := readSafetyFixture(fmt.Sprintf("services-%d-%s.txt", userID, roleShortName(action))); ok {
		if fixture == "" {
			return nil, nil
		}
		out = fixture
	} else {
		var err error
		out, err = systemCommand("cmd", "package", "query-services", "--user", strconv.Itoa(userID), "-a", action, "--brief")
		if err != nil {
			return nil, &queryFailure{code: classifySystemCommandError(err), err: fmt.Errorf("query services %s for user %d: %w", action, userID, err)}
		}
	}
	names, err := parseServicePackages(out)
	if err != nil {
		return nil, &queryFailure{code: "parse", err: fmt.Errorf("query services %s for user %d: %w", action, userID, err)}
	}
	return names, nil
}

// parseServicePackages parses `cmd package query-services --brief`.
//
// The output is deliberately validated as a structure instead of filtering
// "interesting-looking" lines: an error message from a broken binder must not
// be mistaken for "no services registered" and leave the telephony safety
// boundary incomplete.
func parseServicePackages(out string) ([]string, error) {
	out = strings.ReplaceAll(out, "\r\n", "\n")
	lines := strings.Split(out, "\n")
	i := 0
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	if i >= len(lines) {
		return nil, fmt.Errorf("empty query-services output")
	}
	first := strings.TrimSpace(lines[i])
	if first == "No services found" || first == "No services found." {
		return nil, nil
	}
	m := serviceCountHeaderRe.FindStringSubmatch(lines[i])
	if m == nil {
		return nil, fmt.Errorf("unexpected query-services header %q", lines[i])
	}
	expected, err := strconv.Atoi(m[1])
	if err != nil {
		return nil, fmt.Errorf("invalid service count %q", m[1])
	}
	i++

	blockCount := 0
	component := ""
	seen := map[string]bool{}
	var result []string
	for ; i < len(lines); i++ {
		line := strings.TrimSuffix(lines[i], "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if m := serviceBlockRe.FindStringSubmatch(line); m != nil {
			index, err := strconv.Atoi(m[1])
			if err != nil || index != blockCount {
				return nil, fmt.Errorf("unexpected service block %q", line)
			}
			if blockCount > 0 && component == "" {
				return nil, fmt.Errorf("service block %d has no component", blockCount-1)
			}
			blockCount++
			component = ""
			continue
		}
		if serviceAttributeRe.MatchString(line) {
			if blockCount == 0 || component != "" {
				return nil, fmt.Errorf("attribute line outside a service header: %q", line)
			}
			continue
		}
		if blockCount == 0 || component != "" {
			return nil, fmt.Errorf("unexpected query-services output line %q", line)
		}
		cm := serviceComponentRe.FindStringSubmatch(line)
		if cm == nil || !pkgRe.MatchString(cm[1]) || strings.TrimSpace(cm[2]) == "" {
			return nil, fmt.Errorf("invalid service component line %q", line)
		}
		component = cm[1]
		if !seen[component] {
			seen[component] = true
			result = append(result, component)
		}
	}
	if blockCount > 0 && component == "" {
		return nil, fmt.Errorf("service block %d has no component", blockCount-1)
	}
	if blockCount != expected {
		return nil, fmt.Errorf("query-services declared %d services but listed %d", expected, blockCount)
	}
	return result, nil
}

// collectDynamicSafetyPackages queries the standard telephony registration
// points for every user and reports, per user: the discovered packages (with
// their originating query), whether the static phone fallback must cover the
// user, and per-query telemetry.
//
// Fallback triggers (never fail-open): any query fails or times out, or all
// queries succeed but return nothing at all. A query that legitimately comes
// back empty while others succeed (e.g. "No services found" for CarrierService)
// does not trigger the fallback.
func collectDynamicSafetyPackages(users []int) (map[int][]DynamicPkg, map[int]bool, []DynamicQueryTelemetry) {
	byUser := make(map[int][]DynamicPkg, len(users))
	fallbackByUser := make(map[int]bool, len(users))
	var telemetry []DynamicQueryTelemetry
	for _, user := range users {
		seen := map[string]bool{}
		discovered := 0
		record := func(names []string, kind, name string) {
			for _, n := range names {
				if seen[n] {
					continue
				}
				seen[n] = true
				discovered++
				byUser[user] = append(byUser[user], DynamicPkg{Pkg: n, Origin: kind + " " + name})
			}
		}
		for _, role := range telephonyRoles {
			names, tel := timedQuery(user, "role", roleShortName(role), func() ([]string, error) {
				return queryRoleHolders(user, role)
			})
			telemetry = append(telemetry, tel)
			if !tel.OK {
				fallbackByUser[user] = true
				continue
			}
			record(names, "role", roleShortName(role))
		}
		for _, action := range telephonyServices {
			names, tel := timedQuery(user, "service", roleShortName(action), func() ([]string, error) {
				return queryServicePackages(user, action)
			})
			telemetry = append(telemetry, tel)
			if !tel.OK {
				fallbackByUser[user] = true
				continue
			}
			record(names, "service", roleShortName(action))
		}
		if discovered == 0 && !fallbackByUser[user] {
			// All queries succeeded but discovered nothing: treat the dynamic
			// layer as blind and cover the user with the static fallback.
			fallbackByUser[user] = true
		}
	}
	return byUser, fallbackByUser, telemetry
}

// timedQuery runs one dynamic query and records its telemetry.
func timedQuery(user int, kind, name string, fn func() ([]string, error)) ([]string, DynamicQueryTelemetry) {
	tel := DynamicQueryTelemetry{User: user, Kind: kind, Name: name}
	start := time.Now()
	names, err := fn()
	tel.DurationMS = time.Since(start).Milliseconds()
	if err != nil {
		tel.OK = false
		tel.ErrorCode = queryErrorCode(err)
		tel.Error = err.Error()
		return nil, tel
	}
	tel.OK = true
	tel.Packages = len(names)
	return names, tel
}

func lowAppIDRange(userID int) (string, uint32, uint32) {
	base := uint32(userID) * 100000
	return fmt.Sprintf("%d:%d", base, base+9999), base, base + 9999
}

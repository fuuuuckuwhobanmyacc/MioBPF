// Package diagnosex assembles a redacted diagnostic bundle. Corrupt JSON/YAML
// files are omitted with a stated reason rather than echoed verbatim.
package diagnosex

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	"mihomoctl/internal/apppolicy"
	"mihomoctl/internal/breakerx"
	"mihomoctl/internal/buildinfo"
	"mihomoctl/internal/configx"
	"mihomoctl/internal/corex"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/probex"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/rescuex"
)

type FileDiag struct {
	Label   string `json:"label"`
	Path    string `json:"path"`
	Exists  bool   `json:"exists"`
	Size    int64  `json:"size,omitempty"`
	SHA256  string `json:"sha256,omitempty"`
	Status  string `json:"status"` // ok | missing | corrupt | omitted
	Reason  string `json:"reason,omitempty"`
	Content string `json:"content,omitempty"`
}

// CLIInfo captures the identity of the mihomoctl binary that produced the
// bundle. SHA-256 of the running executable lets support tell a stale binary
// from the current release without guessing from behaviour alone.
type CLIInfo struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256,omitempty"`
	Size    int64  `json:"size,omitempty"`
}

// EBPFDiag is the best-effort result of GET /ebpf. Status is "ok" when the
// detailed diagnostics payload was fetched; otherwise it is one of
// "core_not_running", "busy" (HTTP 429), "unreachable", "http_error" or
// "invalid_response". A failure here never fails the diagnostic bundle.
type EBPFDiag struct {
	Status     string         `json:"status"`
	HTTPStatus int            `json:"http_status,omitempty"`
	Error      string         `json:"error,omitempty"`
	Data       map[string]any `json:"data,omitempty"`
}

type Bundle struct {
	GeneratedAt     string           `json:"generated_at"`
	CLI             *CLIInfo         `json:"cli"`
	Probe           *probex.Result   `json:"probe"`
	Core            *corex.Status    `json:"core"`
	Process         map[string]any   `json:"process"`
	EBPF            *EBPFDiag        `json:"ebpf"`
	ExcludeSnapshot *ExcludeSnapshot `json:"exclude_snapshot"`
	// LowAID points at the low-AID snapshot file written next to this bundle
	// (task #023). status=error means the snapshot write failed; the bundle
	// itself still succeeds.
	LowAID        *LowAIDSnapshotRef `json:"low_aid_snapshot,omitempty"`
	Files         []FileDiag         `json:"files"`
	Logs          map[string]string  `json:"logs"`
	RedactionNote string             `json:"redaction_note"`
}

const ebpfDiagnoseTimeout = 2 * time.Second

// collectEBPF fetches the detailed eBPF inspection data on a short deadline.
// The status/Dashboard path keeps using the cheap /ebpf/summary endpoint; only
// the explicit diagnostic bundle requests /ebpf. Any error is downgraded to a
// status value in the bundle so it remains best-effort.
func collectEBPF(p paths.Paths, running bool) *EBPFDiag {
	if !running {
		return &EBPFDiag{Status: "core_not_running"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), ebpfDiagnoseTimeout)
	defer cancel()
	status, data, err := proc.Client(p).EbpfDiagnostics(ctx)
	d := &EBPFDiag{HTTPStatus: status}
	if err != nil {
		switch {
		case status == http.StatusTooManyRequests:
			d.Status = "busy"
		case status == 0:
			d.Status = "unreachable"
		case status >= 200 && status < 300:
			d.Status = "invalid_response"
		default:
			d.Status = "http_error"
		}
		d.Error = redact.String(err.Error())
		return d
	}
	cleaned, ok := redact.Any(data).(map[string]any)
	if !ok {
		d.Status = "invalid_response"
		d.Error = "ebpf response is not a JSON object"
		return d
	}
	d.Status = "ok"
	d.Data = cleaned
	return d
}

// ExcludeSnapshot is the generated exclude-set observability section (task
// #019): switch values, dynamic query durations/error codes, the core version,
// the effective exclude set with layer attribution, and a cross-check against
// the runtime config. It is rebuilt live — diagnose is a manual command, so a
// few package queries are acceptable — and any failure degrades to a recorded
// status instead of failing the bundle.
type ExcludeSnapshot struct {
	GeneratedAt            string                            `json:"generated_at"`
	Status                 string                            `json:"status"` // ok | resolve_failed
	Error                  string                            `json:"error,omitempty"`
	CoreVersion            string                            `json:"core_version"`
	Switches               map[string]any                    `json:"switches"`
	ProtectedPackages      []string                          `json:"protected_packages"`
	StaticFallbackPackages []string                          `json:"static_fallback_packages"`
	DynamicFallback        bool                              `json:"dynamic_fallback"`
	DynamicQueries         []apppolicy.DynamicQueryTelemetry `json:"dynamic_queries,omitempty"`
	Effective              []apppolicy.EffectiveExclude      `json:"effective_excludes,omitempty"`
	ExcludePackages        []string                          `json:"exclude_packages,omitempty"`
	RuntimeExcludeUID      []uint32                          `json:"runtime_exclude_uid,omitempty"`
	RuntimeExcludeUIDRange []string                          `json:"runtime_exclude_uid_range,omitempty"`
	RuntimeExcludePackage  []string                          `json:"runtime_exclude_package,omitempty"`
	RuntimeConfigSHA256    string                            `json:"runtime_config_sha256,omitempty"`
	Consistent             *bool                             `json:"consistent,omitempty"`
}

// autostartSwitch mirrors the CLI autostart view without importing the cmd
// package (cmd depends on diangosex): missing file means the fresh-install
// default, off.
func autostartSwitch(p paths.Paths) string {
	data, err := os.ReadFile(p.AutostartFile())
	if err != nil {
		return "off"
	}
	if strings.TrimSpace(string(data)) == "on" {
		return "on"
	}
	return "off"
}

func toUIDList(v any) ([]uint32, bool) {
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]uint32, 0, len(list))
	for _, item := range list {
		switch x := item.(type) {
		case int:
			out = append(out, uint32(x))
		case int64:
			out = append(out, uint32(x))
		case float64:
			out = append(out, uint32(x))
		case uint64:
			out = append(out, uint32(x))
		default:
			return nil, false
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, true
}

func toStringList(v any) ([]string, bool) {
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		s, ok2 := item.(string)
		if !ok2 {
			return nil, false
		}
		out = append(out, s)
	}
	sort.Strings(out)
	return out, true
}

// runtimeExcludeSets reads the live exclude-uid / exclude-uid-range /
// exclude-package lists from the merged runtime config's ebpf listener.
func runtimeExcludeSets(p paths.Paths) (uids []uint32, ranges []string, packages []string, ok bool) {
	m, err := configx.LoadRuntimeMap(p)
	if err != nil {
		return nil, nil, nil, false
	}
	listeners, _ := m["listeners"].([]any)
	for _, l := range listeners {
		lm, ok2 := l.(map[string]any)
		if !ok2 || fmt.Sprint(lm["type"]) != "ebpf" {
			continue
		}
		local, ok3 := lm["local"].(map[string]any)
		if !ok3 {
			return nil, nil, nil, false
		}
		uids, ok = toUIDList(local["exclude-uid"])
		if !ok {
			return nil, nil, nil, false
		}
		if v, present := local["exclude-uid-range"]; present {
			ranges, ok = toStringList(v)
			if !ok {
				return nil, nil, nil, false
			}
		}
		if v, present := local["exclude-package"]; present {
			packages, ok = toStringList(v)
			if !ok {
				return nil, nil, nil, false
			}
		}
		return uids, ranges, packages, true
	}
	return nil, nil, nil, false
}

// effectiveMatchesRuntime compares a freshly resolved policy against the
// runtime config lists. Task #020 (v3 stage 2): Apply no longer injects uid 0,
// so the expected uid set is exactly the resolution's exclude set; the
// telephony/controller boundary is compared as package names (task #020
// addendum).
func effectiveMatchesRuntime(res *apppolicy.Resolution, uids []uint32, ranges []string, packages []string) bool {
	expected := append([]uint32{}, res.ExcludeUID...)
	sort.Slice(expected, func(i, j int) bool { return expected[i] < expected[j] })
	if len(expected) != len(uids) {
		return false
	}
	for i := range expected {
		if expected[i] != uids[i] {
			return false
		}
	}
	want := append([]string{}, res.ExcludeUIDRange...)
	sort.Strings(want)
	if len(want) != len(ranges) {
		return false
	}
	for i := range want {
		if want[i] != ranges[i] {
			return false
		}
	}
	wantPkgs := append([]string{}, res.ExcludePackage...)
	sort.Strings(wantPkgs)
	if len(wantPkgs) != len(packages) {
		return false
	}
	for i := range wantPkgs {
		if wantPkgs[i] != packages[i] {
			return false
		}
	}
	return true
}

func collectExcludeSnapshot(p paths.Paths, core *corex.Status) *ExcludeSnapshot {
	s := &ExcludeSnapshot{
		GeneratedAt:            time.Now().UTC().Format(time.RFC3339),
		ProtectedPackages:      append([]string{}, apppolicy.ProtectedPackages...),
		StaticFallbackPackages: append([]string{}, apppolicy.StaticPhoneFallbackPackages...),
		Switches: map[string]any{
			"autostart":        autostartSwitch(p),
			"app_policy_mode":  "unknown",
			"dynamic_fallback": false,
		},
	}
	if core != nil {
		if core.Version != "" {
			s.CoreVersion = core.Version
		} else {
			s.CoreVersion = core.PinnedVersion
		}
	}
	pol, err := apppolicy.ParseFile(p.ConfigFragment("app-policy.conf"))
	if err != nil {
		s.Status = "resolve_failed"
		s.Error = redact.String(err.Error())
		return s
	}
	res, rerr := apppolicy.Resolve(pol)
	if rerr != nil {
		s.Status = "resolve_failed"
		s.Error = redact.String(rerr.Error())
		return s
	}
	s.Status = "ok"
	s.Switches["app_policy_mode"] = res.Mode
	s.Switches["dynamic_fallback"] = res.DynamicFallback
	s.DynamicFallback = res.DynamicFallback
	for _, q := range res.DynamicQueries {
		q.Error = redact.String(q.Error)
		s.DynamicQueries = append(s.DynamicQueries, q)
	}
	s.Effective = res.Effective
	s.ExcludePackages = append([]string{}, res.ExcludePackage...)
	if sha, serr := fsx.SHA256File(p.RuntimeConfig()); serr == nil {
		s.RuntimeConfigSHA256 = sha
	}
	if uids, ranges, packages, ok := runtimeExcludeSets(p); ok {
		s.RuntimeExcludeUID = uids
		s.RuntimeExcludeUIDRange = ranges
		s.RuntimeExcludePackage = packages
		consistent := effectiveMatchesRuntime(res, uids, ranges, packages)
		s.Consistent = &consistent
	}
	return s
}

// selfCLIInfo hashes the running mihomoctl binary. os.Executable is used
// instead of p.CtlBin() so the reported hash always matches the code that
// actually generated the bundle (including ad-hoc /data/local/tmp builds).
func selfCLIInfo() *CLIInfo {
	info := &CLIInfo{Version: buildinfo.Version}
	exe, err := os.Executable()
	if err != nil {
		return info
	}
	if st, serr := os.Stat(exe); serr == nil {
		info.Size = st.Size()
	}
	if sum, herr := fsx.SHA256File(exe); herr == nil {
		info.SHA256 = sum
	}
	return info
}

func diagYAML(label, path string, include bool) FileDiag {
	fd := FileDiag{Label: label, Path: path}
	st, err := os.Stat(path)
	if err != nil {
		fd.Status = "missing"
		return fd
	}
	fd.Exists = true
	fd.Size = st.Size()
	data, err := os.ReadFile(path)
	if err != nil {
		fd.Status = "omitted"
		fd.Reason = "read failed: " + err.Error()
		return fd
	}
	fd.SHA256 = fsx.SHA256Bytes(data)
	var node yaml.Node
	if err := yaml.Unmarshal(data, &node); err != nil {
		fd.Status = "corrupt"
		fd.Reason = "YAML parse failed; content omitted: " + err.Error()
		return fd
	}
	fd.Status = "ok"
	if include {
		if len(data) > 96<<10 {
			fd.Content = redact.String(string(data[:96<<10])) + "\n# ... truncated ..."
		} else {
			fd.Content = redact.String(string(data))
		}
	}
	return fd
}

func diagJSON(label, path string) FileDiag {
	fd := FileDiag{Label: label, Path: path}
	st, err := os.Stat(path)
	if err != nil {
		fd.Status = "missing"
		return fd
	}
	fd.Exists = true
	fd.Size = st.Size()
	data, err := os.ReadFile(path)
	if err != nil {
		fd.Status = "omitted"
		fd.Reason = "read failed: " + err.Error()
		return fd
	}
	fd.SHA256 = fsx.SHA256Bytes(data)
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		fd.Status = "corrupt"
		fd.Reason = "JSON parse failed; content omitted: " + err.Error()
		return fd
	}
	fd.Status = "ok"
	clean := redact.Any(v)
	b, merr := json.MarshalIndent(clean, "", "  ")
	if merr != nil {
		fd.Status = "omitted"
		fd.Reason = "marshal failed"
		return fd
	}
	fd.Content = string(b)
	return fd
}

func diagText(label, path string) FileDiag {
	fd := FileDiag{Label: label, Path: path}
	st, err := os.Stat(path)
	if err != nil {
		fd.Status = "missing"
		return fd
	}
	fd.Exists = true
	fd.Size = st.Size()
	data, err := os.ReadFile(path)
	if err != nil {
		fd.Status = "omitted"
		fd.Reason = "read failed: " + err.Error()
		return fd
	}
	fd.SHA256 = fsx.SHA256Bytes(data)
	fd.Status = "ok"
	fd.Content = redact.String(string(data))
	return fd
}

// Build collects a redacted bundle without mutating any state.
func Build(p paths.Paths) *Bundle {
	b := &Bundle{
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		CLI:           selfCLIInfo(),
		Probe:         probex.Probe(),
		Core:          corex.StatusOf(p),
		Process:       map[string]any{},
		Logs:          map[string]string{},
		RedactionNote: "Subscription URLs, tokens, secrets, custom headers, node credentials and bearer values are replaced with ***. Corrupt JSON/YAML files have their content omitted and a reason recorded.",
	}
	running, pid := proc.IsRunning(p)
	eff := proc.ReadEffective(p)
	b.Process = map[string]any{
		"running":            running,
		"pid":                pid,
		"effective":          redact.Any(structToMap(eff)),
		"stopped_marker":     fsx.Exists(p.StoppedMarker()),
		"circuit_open":       fsx.Exists(p.CircuitMarker()),
		"tx_journal_present": fsx.Exists(p.TxJournal()),
	}
	// Circuit breaker visibility (task #021): persisted tripped/cooldown state
	// plus the recent feed summary. Distinct from circuit_open above, which is
	// service.sh's daemon fast-failure circuit.
	if bst, berr := breakerx.LoadState(p.BreakerState()); berr == nil {
		b.Process["circuit_breaker"] = map[string]any{
			"tripped":        bst.Tripped,
			"reason":         bst.Reason,
			"tripped_at":     bst.TrippedAt,
			"cooldown_until": bst.CooldownUntil,
			"locked":         bst.Locked(time.Now()),
			"reset_at":       bst.ResetAt,
			"trips":          len(bst.Trips),
			"evidence":       bst.Evidence,
		}
	} else {
		b.Process["circuit_breaker"] = map[string]any{
			"state": "unreadable",
			"note":  redact.String(berr.Error()),
		}
	}
	// TTL rescue visibility (task #022a): the persisted rescue window (enabled/
	// expires_at/remaining_sec/source) so the bundle explains a temporary
	// full-exclusion overlay next to the breaker state. A corrupt state
	// degrades visibly.
	if rst, rerr := rescuex.LoadState(p.RescueState()); rerr == nil {
		b.Process["ttl_rescue"] = rst.Summary(time.Now())
	} else {
		b.Process["ttl_rescue"] = map[string]any{
			"state": "unreadable",
			"note":  redact.String(rerr.Error()),
		}
	}
	// App-policy migration visibility (task #022b): the persisted schema
	// migration record (from/to, dropped legacy exclusion entries, mode, time)
	// so the bundle explains why legacy exclusion rows are gone. A corrupt
	// record degrades visibly instead of fabricating one.
	if rec, rerr := apppolicy.LoadMigrationRecord(p.AppPolicyMigration()); rerr == nil {
		b.Process["app_policy_migration"] = rec.Summary()
	} else {
		b.Process["app_policy_migration"] = map[string]any{
			"state": "unreadable",
			"note":  redact.String(rerr.Error()),
		}
	}
	b.EBPF = collectEBPF(p, running)
	b.ExcludeSnapshot = collectExcludeSnapshot(p, b.Core)
	b.Files = append(b.Files,
		diagYAML("config/base.yaml", p.ConfigFragment("base.yaml"), true),
		diagYAML("config/inbound.yaml", p.ConfigFragment("inbound.yaml"), true),
		diagYAML("config/dns.yaml", p.ConfigFragment("dns.yaml"), true),
		diagYAML("config/proxy-groups.yaml", p.ConfigFragment("proxy-groups.yaml"), true),
		diagYAML("config/rules.yaml", p.ConfigFragment("rules.yaml"), true),
		diagYAML("config/custom.yaml", p.ConfigFragment("custom.yaml"), true),
		diagJSON("config/custom-rules.json", p.CustomRulesFile()),
		diagText("config/app-policy.conf", p.ConfigFragment("app-policy.conf")),
		diagJSON("subscriptions/meta.json", p.SubMeta()),
		diagJSON("cache/nodes-index.json", p.NodesIndex()),
		diagJSON("cache/revisions.json", p.RevisionsFile()),
		diagJSON("cache/app-policy-migration.json", p.AppPolicyMigration()),
		diagYAML("runtime/config.yaml", p.RuntimeConfig(), true),
		diagJSON("effective-state.json", p.EffectiveState()),
	)
	if files, err := filepath.Glob(filepath.Join(p.ProvidersDir(), "*.yaml")); err == nil {
		for _, f := range files {
			b.Files = append(b.Files, diagYAML("subscriptions/providers/"+filepath.Base(f), f, false))
		}
	}
	if files, err := filepath.Glob(filepath.Join(p.RulesDir(), "*.mrs")); err == nil {
		for _, f := range files {
			fd := FileDiag{Label: "rules/" + filepath.Base(f), Path: f}
			if st, serr := os.Stat(f); serr == nil {
				fd.Exists = true
				fd.Size = st.Size()
				fd.SHA256, _ = fsx.SHA256File(f)
				if st.Size() < 64 {
					fd.Status = "corrupt"
					fd.Reason = "file too small to be a valid .mrs"
				} else {
					fd.Status = "ok"
				}
			} else {
				fd.Status = "missing"
			}
			b.Files = append(b.Files, fd)
		}
	}
	b.Logs["mihomo.log"] = redact.String(fsx.TailFile(p.CoreLog(), 80, 16<<10))
	b.Logs["service.log"] = redact.String(fsx.TailFile(p.ServiceLog(), 80, 8<<10))
	journal := p.TxJournal()
	if data, err := os.ReadFile(journal); err == nil {
		b.Logs["tx.journal"] = redact.String(string(data))
	}
	return b
}

func structToMap(v any) map[string]any {
	b, _ := json.Marshal(v)
	m := map[string]any{}
	_ = json.Unmarshal(b, &m)
	return m
}

// Write saves the bundle to the logs directory (or the given path).
func Write(p paths.Paths, b *Bundle, outPath string) (string, []byte, error) {
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return "", nil, errs.Wrap(errs.CodeInternal, err, "marshal diagnostic bundle")
	}
	data = append(data, '\n')
	if strings.TrimSpace(outPath) == "" {
		stamp := time.Now().UTC().Format("20060102T150405Z")
		outPath = filepath.Join(p.LogsDir(), fmt.Sprintf("diagnose-%s.json", stamp))
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return "", nil, err
	}
	if err := fsx.AtomicWriteFile(outPath, data, 0o600); err != nil {
		return "", nil, errs.Wrap(errs.CodeInternal, err, "write diagnostic bundle")
	}
	if strings.TrimSpace(outPath) == "" || filepath.Dir(outPath) == filepath.Clean(p.LogsDir()) {
		CleanupOldDiagnostics(p, outPath)
	}
	return outPath, data, nil
}

// CleanupOldDiagnostics removes auto-generated diagnostic bundles while keeping
// the freshly written one. Explicit --out files outside the log directory are
// never touched.
func CleanupOldDiagnostics(p paths.Paths, keepPath string) {
	matches, err := filepath.Glob(filepath.Join(p.LogsDir(), "diagnose-*.json"))
	if err != nil {
		return
	}
	keep := filepath.Clean(keepPath)
	for _, m := range matches {
		if filepath.Clean(m) == keep {
			continue
		}
		_ = os.Remove(m)
	}
}

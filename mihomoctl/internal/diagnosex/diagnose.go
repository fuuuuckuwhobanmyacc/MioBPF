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
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	"mihomoctl/internal/buildinfo"
	"mihomoctl/internal/corex"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/probex"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/redact"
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
	GeneratedAt   string            `json:"generated_at"`
	CLI           *CLIInfo          `json:"cli"`
	Probe         *probex.Result    `json:"probe"`
	Core          *corex.Status     `json:"core"`
	Process       map[string]any    `json:"process"`
	EBPF          *EBPFDiag         `json:"ebpf"`
	Files         []FileDiag        `json:"files"`
	Logs          map[string]string `json:"logs"`
	RedactionNote string            `json:"redaction_note"`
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
	b.EBPF = collectEBPF(p, running)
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
		diagJSON("data/core-meta.json", p.CoreMeta()),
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

// Package diagnosex assembles a redacted diagnostic bundle. Corrupt JSON/YAML
// files are omitted with a stated reason rather than echoed verbatim.
package diagnosex

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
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

type Bundle struct {
	GeneratedAt   string            `json:"generated_at"`
	Probe         *probex.Result    `json:"probe"`
	Core          *corex.Status     `json:"core"`
	Process       map[string]any    `json:"process"`
	Files         []FileDiag        `json:"files"`
	Logs          map[string]string `json:"logs"`
	RedactionNote string            `json:"redaction_note"`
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
	b.Files = append(b.Files,
		diagYAML("config/base.yaml", p.ConfigFragment("base.yaml"), true),
		diagYAML("config/inbound.yaml", p.ConfigFragment("inbound.yaml"), true),
		diagYAML("config/dns.yaml", p.ConfigFragment("dns.yaml"), true),
		diagYAML("config/proxy-groups.yaml", p.ConfigFragment("proxy-groups.yaml"), true),
		diagYAML("config/rules.yaml", p.ConfigFragment("rules.yaml"), true),
		diagYAML("config/custom.yaml", p.ConfigFragment("custom.yaml"), true),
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

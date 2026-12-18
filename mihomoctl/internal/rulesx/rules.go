// Package rulesx refreshes offline rule-set files transactionally and hot
// reloads them through the mihomo controller when the core is running.
package rulesx

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/httpc"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/txn"
)

var DefaultSources = map[string]string{
	"cn_ip":     "https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/meta/geo/geoip/cn.mrs",
	"cn_domain": "https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/meta/geo/geosite/cn.mrs",
}

type Source struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256,omitempty"`
}

type SourcesFile struct {
	Schema  int               `json:"schema"`
	Sources map[string]Source `json:"sources"`
}

type UpdateResult struct {
	Name        string `json:"name"`
	OK          bool   `json:"ok"`
	Error       string `json:"error,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	Bytes       int    `json:"bytes,omitempty"`
	HotReloaded bool   `json:"hot_reloaded,omitempty"`
	Restarted   bool   `json:"restarted,omitempty"`
	RolledBack  bool   `json:"rolled_back,omitempty"`
}

type runtimeOps struct {
	running        func(paths.Paths) (bool, int)
	bypassRuleSets func(paths.Paths) (map[string]bool, error)
	hotReload      func(paths.Paths, string) error
	restart        func(paths.Paths) error
}

var defaultRuntimeOps = runtimeOps{
	running:        proc.IsRunning,
	bypassRuleSets: loadBypassRuleSets,
	hotReload:      reloadRule,
	restart:        restartCore,
}

var nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,47}$`)

func normalizeName(name string) string {
	return strings.TrimSuffix(strings.TrimSpace(name), ".mrs")
}

func LoadSources(p paths.Paths) (map[string]Source, error) {
	out := map[string]Source{}
	for n, u := range DefaultSources {
		out[n] = Source{URL: u}
	}
	data, err := os.ReadFile(p.RulesSources())
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return nil, errs.Wrap(errs.CodeInternal, err, "read rules/sources.json")
	}
	var sf SourcesFile
	if err := json.Unmarshal(data, &sf); err != nil {
		return nil, errs.Wrap(errs.CodeCorrupt, err, "rules/sources.json is corrupt")
	}
	for n, s := range sf.Sources {
		out[n] = s
	}
	return out, nil
}

func ValidateMRS(data []byte) error {
	if len(data) == 0 {
		return errs.New(errs.CodeValidate, "rule set file is empty")
	}
	if len(data) < 64 {
		return errs.New(errs.CodeValidate, "rule set file is too small to be a valid .mrs")
	}
	// .mrs files are zstd frames with a 4-byte magic number.
	if !(data[0] == 0x28 && data[1] == 0xb5 && data[2] == 0x2f && data[3] == 0xfd) {
		return errs.New(errs.CodeValidate, "rule set is not a valid .mrs (missing zstd magic header); refusing HTML/error page or corrupt data")
	}
	return nil
}

func fetchRule(src string, expectedSHA string) ([]byte, error) {
	src = strings.TrimSpace(src)
	if src == "" {
		return nil, errs.New(errs.CodeUsage, "empty rule source URL")
	}
	var data []byte
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		req, err := http.NewRequest(http.MethodGet, src, nil)
		if err != nil {
			return nil, errs.Wrap(errs.CodeUsage, err, "invalid rule URL")
		}
		req.Header.Set("User-Agent", "mihomoctl/1.0 (Clash.Meta)")
		client := httpc.Client(60 * time.Second)
		resp, err := client.Do(req)
		if err != nil {
			return nil, errs.Wrap(errs.CodeFetch, err, "download rule set")
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, errs.New(errs.CodeFetch, "rule server returned HTTP %d", resp.StatusCode)
		}
		const maxSize = 64 << 20
		buf, rerr := io.ReadAll(io.LimitReader(resp.Body, maxSize+1))
		if rerr != nil {
			return nil, errs.Wrap(errs.CodeFetch, rerr, "read rule set response")
		}
		if len(buf) > maxSize {
			return nil, errs.New(errs.CodeFetch, "rule set exceeds %d bytes", maxSize)
		}
		data = buf
	} else {
		local := strings.TrimPrefix(src, "file://")
		if strings.Contains(local, "://") {
			return nil, errs.New(errs.CodeUsage, "unsupported rule source scheme")
		}
		buf, err := os.ReadFile(local)
		if err != nil {
			return nil, errs.Wrap(errs.CodeFetch, err, "read local rule set")
		}
		data = buf
	}
	if err := ValidateMRS(data); err != nil {
		return nil, err
	}
	if expectedSHA != "" {
		got := strings.ToLower(fsx.SHA256Bytes(data))
		if got != strings.ToLower(strings.TrimSpace(expectedSHA)) {
			return nil, errs.New(errs.CodeValidate, "sha256 mismatch: expected %s, got %s", expectedSHA, got)
		}
	}
	return data, nil
}

func reloadRule(p paths.Paths, name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	client := proc.Client(p)
	err := client.UpdateRuleProvider(ctx, name)
	if err == nil {
		return nil
	}
	var apiErr *errs.Error
	if errorsAs(err, &apiErr) && apiErr.Code == errs.CodeAPI && strings.Contains(apiErr.Message, "404") {
		// The running config may not know this provider yet; try a full config reload.
		if rerr := client.ReloadConfig(ctx, p.RuntimeConfig(), false); rerr == nil {
			return nil
		}
	}
	return err
}

func errorsAs(err error, target **errs.Error) bool {
	if e, ok := err.(*errs.Error); ok {
		*target = e
		return true
	}
	return false
}

func UpdateOne(p paths.Paths, name, urlOverride, shaOverride string) (*UpdateResult, error) {
	return updateOne(p, name, urlOverride, shaOverride, defaultRuntimeOps)
}

func updateOne(p paths.Paths, name, urlOverride, shaOverride string, ops runtimeOps) (*UpdateResult, error) {
	name = normalizeName(name)
	if !nameRe.MatchString(name) {
		return nil, errs.New(errs.CodeUsage, "invalid rule name %q", name)
	}
	lock, err := fsx.AcquireLock(p.LockFile())
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternal, err, "acquire CLI lock")
	}
	defer lock.Release()

	res := &UpdateResult{Name: name}
	sources, err := LoadSources(p)
	if err != nil {
		res.Error = err.Error()
		return res, err
	}
	src, ok := sources[name]
	if !ok {
		res.Error = "no update source configured for rule " + name
		return res, errs.New(errs.CodeNotFound, "no update source configured for rule %q (add it to rules/sources.json)", name)
	}
	if strings.TrimSpace(urlOverride) != "" {
		src.URL = urlOverride
	}
	if strings.TrimSpace(shaOverride) != "" {
		src.SHA256 = shaOverride
	}
	data, ferr := fetchRule(src.URL, src.SHA256)
	if ferr != nil {
		res.Error = redact.String(ferr.Error())
		return res, ferr
	}

	target := p.RuleFile(name)
	hadTarget := fsx.Exists(target)
	running, _ := ops.running(p)
	bypassReferenced := false
	if running {
		sets, berr := ops.bypassRuleSets(p)
		if berr != nil {
			res.Error = redact.String(berr.Error())
			return res, berr
		}
		bypassReferenced = sets[name]
	}

	snap := txn.Capture(target)
	if hadTarget {
		if berr := fsx.CopyFile(target, target+".bak", 0o600); berr != nil {
			res.Error = redact.String(berr.Error())
			return res, errs.Wrap(errs.CodeInternal, berr, "back up rule file")
		}
	}
	if werr := fsx.AtomicWriteFile(target, data, 0o600); werr != nil {
		restoreErr := restoreRuleFile(target, hadTarget, snap)
		if restoreErr != nil {
			res.Error = redact.String(fmt.Sprintf("%v; restore old rule failed: %v", werr, restoreErr))
		} else {
			res.RolledBack = true
			res.Error = redact.String(werr.Error())
		}
		return res, errs.Wrap(errs.CodeInternal, werr, "write rule file")
	}

	if running {
		if bypassReferenced {
			if rerr := ops.restart(p); rerr != nil {
				restoreErr := restoreRuleFile(target, hadTarget, snap)
				// Try to bring the core back up with the old rule file even when
				// restoring the file itself failed, so the device does not stay offline.
				recoveryErr := ops.restart(p)
				res.RolledBack = restoreErr == nil
				parts := []string{fmt.Sprintf("rule restart failed: %v", redact.String(rerr.Error()))}
				if restoreErr != nil {
					parts = append(parts, fmt.Sprintf("restore old rule failed: %v", redact.String(restoreErr.Error())))
				} else {
					parts = append(parts, "old rule file restored")
				}
				if recoveryErr != nil {
					parts = append(parts, fmt.Sprintf("recovery restart failed: %v", redact.String(recoveryErr.Error())))
				} else {
					parts = append(parts, "core restarted with old rule")
				}
				msg := strings.Join(parts, "; ")
				res.Error = redact.String(msg)
				return res, errs.New(errorCode(rerr), "%s", msg)
			}
			res.Restarted = true
		} else {
			if rerr := ops.hotReload(p, name); rerr != nil {
				restoreErr := restoreRuleFile(target, hadTarget, snap)
				if restoreErr != nil {
					msg := fmt.Sprintf("rule reload failed: %v; restore old rule failed: %v", redact.String(rerr.Error()), redact.String(restoreErr.Error()))
					res.Error = redact.String(msg)
					return res, errs.New(errorCode(rerr), "%s", msg)
				}
				res.RolledBack = true
				res.Error = redact.String(rerr.Error())
				return res, rerr
			}
			res.HotReloaded = true
		}
	}
	res.OK = true
	res.Bytes = len(data)
	res.SHA256 = fsx.SHA256Bytes(data)
	return res, nil
}

// restoreRuleFile restores the previous rule file. The persistent .bak file is the
// primary source; the in-memory snapshot covers updates of a newly created rule file
// (where no .bak exists) and unusual .bak write failures.
func restoreRuleFile(target string, hadTarget bool, snap *txn.Snapshot) error {
	if hadTarget {
		if err := fsx.CopyFile(target+".bak", target, 0o600); err == nil {
			return nil
		}
	}
	return snap.Restore()
}

func errorCode(err error) string {
	if e, ok := err.(*errs.Error); ok {
		return e.Code
	}
	return errs.CodeInternal
}

func UpdateAll(p paths.Paths) ([]*UpdateResult, error) {
	sources, err := LoadSources(p)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(sources))
	for n := range sources {
		names = append(names, n)
	}
	sort.Strings(names)
	out := []*UpdateResult{}
	for _, n := range names {
		res, _ := UpdateOne(p, n, "", "")
		if res == nil {
			res = &UpdateResult{Name: n, OK: false}
		}
		out = append(out, res)
	}
	return out, nil
}

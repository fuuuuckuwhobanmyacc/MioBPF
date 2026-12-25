package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"mihomoctl/internal/apppolicy"
	"mihomoctl/internal/configx"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/nest"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/store"
	"mihomoctl/internal/txn"
)

func parsePolicyKey(key string) (int, string, error) {
	i := strings.Index(key, ":")
	if i <= 0 || i == len(key)-1 {
		return 0, "", errs.New(errs.CodeUsage, "key must be <user-id>:<package>, got %q", key)
	}
	uid, err := strconv.Atoi(key[:i])
	if err != nil {
		return 0, "", errs.New(errs.CodeUsage, "user id must be an integer in %q", key)
	}
	pkg := key[i+1:]
	if err := apppolicy.ValidateKey(uid, pkg); err != nil {
		return 0, "", errs.New(errs.CodeUsage, "%s", err.Error())
	}
	return uid, pkg, nil
}

func policyFileText(p paths.Paths) (string, error) {
	data, err := os.ReadFile(p.ConfigFragment("app-policy.conf"))
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", errs.Wrap(errs.CodeInternal, err, "read app-policy.conf")
	}
	return string(data), nil
}

func applyPolicyText(p paths.Paths, newText string, force bool) (map[string]any, error) {
	return applyPolicyTextChecked(p, newText, force, "")
}

// applyPolicyTextChecked is the single write path for app-policy.conf. When
// expected is non-empty it must equal the SHA-256 of the file at lock time, so
// an App draft cannot silently overwrite an external edit.
func applyPolicyTextChecked(p paths.Paths, newText string, force bool, expected string) (map[string]any, error) {
	path := p.ConfigFragment("app-policy.conf")
	if _, perr := apppolicy.Parse(newText); perr != nil {
		return nil, errs.Wrap(errs.CodeValidate, perr, "invalid app-policy.conf")
	}
	res, err := withLock(p, func() (any, error) {
		oldData, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			return nil, errs.Wrap(errs.CodeInternal, err, "read app-policy.conf")
		}
		if expected != "" && fsx.SHA256Bytes(oldData) != expected {
			return nil, errs.New(errs.CodeConflict, "app-policy.conf changed since the draft was loaded; reload before saving")
		}
		if !force {
			revs, rerr := store.LoadRevisions(p.RevisionsFile())
			if rerr != nil {
				return nil, rerr
			}
			if oldData != nil {
				if cerr := revs.Check("app-policy.conf", fsx.SHA256Bytes(oldData)); cerr != nil {
					return nil, cerr
				}
			}
		}
		snap := txn.Capture(path, p.RuntimeConfig(), p.RuntimeConfigBak(), p.NodesIndex(), p.RevisionsFile())
		if werr := fsx.AtomicWriteFile(path, []byte(newText), 0o600); werr != nil {
			return nil, errs.Wrap(errs.CodeInternal, werr, "write app-policy.conf")
		}
		b, berr := configx.Build(p)
		if berr != nil {
			snap.Restore()
			return nil, berr
		}
		if cerr := configx.Commit(p, b); cerr != nil {
			snap.Restore()
			return nil, cerr
		}
		out := obj(map[string]any{
			"app_policy":     b.AppPolicy,
			"runtime_sha256": b.SHA256,
			"revision":       fsx.SHA256Bytes([]byte(newText)),
			"warnings":       b.Warnings,
			"hot_reloaded":   false,
		})
		if running, _ := proc.IsRunning(p); running {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			rerr := proc.Client(p).ReloadConfig(ctx, p.RuntimeConfig(), false)
			cancel()
			if rerr != nil {
				out["hot_reload_error"] = redact.String(rerr.Error())
			} else {
				out["hot_reloaded"] = true
			}
		}
		return out, nil
	})
	if err != nil {
		return nil, err
	}
	m, _ := res.(map[string]any)
	return m, nil
}

func cmdApps(args []string, stdin io.Reader) (any, error) {
	if len(args) == 0 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl apps list | apps set <user-id>:<package> <proxy|bypass> | apps remove <user-id>:<package> | apps apply --format json|text --stdin | apps sync"))
	}
	p := paths.Load()
	path := p.ConfigFragment("app-policy.conf")
	apppolicy.InvalidateResolver()
	switch args[0] {
	case "list":
		a, err := nest.Parse(args[1:], "quiet")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "apps list"))
		}
		if len(a.Pos) != 0 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl apps list"))
		}
		pol, perr := apppolicy.ParseFile(path)
		if perr != nil {
			return nil, errs.Wrap(errs.CodeValidate, perr, "invalid app-policy.conf")
		}
		res, rerr := apppolicy.Resolve(pol)
		if rerr != nil {
			return nil, errs.Wrap(errs.CodeInternal, rerr, "resolve app policy")
		}
		return obj(map[string]any{
			"policy_file":       path,
			"policy_schema":     pol.SchemaOrLegacy(),
			"mode":              res.Mode,
			"revision":          policyRevision(path),
			"entries":           res.Entries,
			"include_uid":       res.IncludeUID,
			"exclude_uid":       res.ExcludeUID,
			"exclude_uid_range": res.ExcludeUIDRange,
			"exclude_package":   res.ExcludePackage,
			"unresolved":        res.Unresolved,
			"warnings":          res.Warnings,
			"note":              "policy_schema is declared by a `# app-policy-schema:` comment (current: 2); schema-1 files are migrated by `mihomoctl init`/merge with an explicit record. Explicit mode (off/blacklist/whitelist) is stored in a `# app-policy-mode:` comment; files without it keep the old inference. Proxy/bypass rows are two independent dormant lists. Platform critical AIDs are always excluded by UID; the telephony boundary and controller are excluded by package name (the core resolves them to UIDs at startup).",
		}), nil
	case "set":
		a, err := nest.Parse(args[1:], "force")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "apps set"))
		}
		if len(a.Pos) != 2 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl apps set <user-id>:<package> <proxy|bypass> [--force]"))
		}
		uid, pkg, kerr := parsePolicyKey(a.Pos[0])
		if kerr != nil {
			return nil, kerr
		}
		mode, merr := apppolicy.NormalizeMode(a.Pos[1])
		if merr != nil {
			return fail(errs.New(errs.CodeUsage, "%v", merr))
		}
		text, terr := policyFileText(p)
		if terr != nil {
			return nil, terr
		}
		pol, perr := apppolicy.Parse(text)
		if perr != nil {
			return nil, errs.Wrap(errs.CodeValidate, perr, "existing app-policy.conf is invalid; fix it first")
		}
		lines := strings.Split(strings.TrimRight(text, "\r\n"), "\n")
		if strings.TrimSpace(text) == "" {
			lines = nil
		}
		matched := make([]int, 0, 2)
		key := a.Pos[0]
		for _, e := range pol.Entries {
			if e.UserID == uid && e.Package == pkg {
				idx := e.Line - 1
				if idx >= 0 && idx < len(lines) {
					matched = append(matched, idx)
				}
			}
		}
		replaced := len(matched) > 0
		if !replaced {
			lines = append(lines, key+" "+mode)
		} else {
			first := matched[0]
			comment := ""
			if ci := strings.Index(lines[first], "#"); ci >= 0 {
				comment = " " + strings.TrimSpace(lines[first][ci:])
			}
			lines[first] = key + " " + mode + comment
			drop := map[int]bool{}
			for _, idx := range matched[1:] {
				drop[idx] = true
			}
			if len(drop) > 0 {
				filtered := make([]string, 0, len(lines)-len(drop))
				for i, line := range lines {
					if !drop[i] {
						filtered = append(filtered, line)
					}
				}
				lines = filtered
			}
		}
		newText := strings.Join(lines, "\n") + "\n"
		out, aerr := applyPolicyText(p, newText, a.Has("force"))
		if aerr != nil {
			return nil, aerr
		}
		out["changed"] = map[string]any{"user_id": uid, "package": pkg, "mode": mode, "replaced": replaced}
		return out, nil
	case "remove":
		a, err := nest.Parse(args[1:], "force")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "apps remove"))
		}
		if len(a.Pos) != 1 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl apps remove <user-id>:<package> [--force]"))
		}
		uid, pkg, kerr := parsePolicyKey(a.Pos[0])
		if kerr != nil {
			return nil, kerr
		}
		text, terr := policyFileText(p)
		if terr != nil {
			return nil, terr
		}
		pol, perr := apppolicy.Parse(text)
		if perr != nil {
			return nil, errs.Wrap(errs.CodeValidate, perr, "existing app-policy.conf is invalid")
		}
		lines := strings.Split(strings.TrimRight(text, "\r\n"), "\n")
		drop := map[int]bool{}
		for _, e := range pol.Entries {
			if e.UserID == uid && e.Package == pkg && e.Line > 0 && e.Line <= len(lines) {
				drop[e.Line-1] = true
			}
		}
		if len(drop) == 0 {
			return fail(errs.New(errs.CodeNotFound, "entry %d:%s not found in app-policy.conf", uid, pkg))
		}
		kept := make([]string, 0, len(lines)-len(drop))
		for i, line := range lines {
			if !drop[i] {
				kept = append(kept, line)
			}
		}
		lines = kept
		newText := strings.Join(lines, "\n")
		if strings.TrimSpace(newText) != "" {
			newText += "\n"
		}
		out, aerr := applyPolicyText(p, newText, a.Has("force"))
		if aerr != nil {
			return nil, aerr
		}
		out["removed"] = map[string]any{"user_id": uid, "package": pkg}
		return out, nil
	case "sync":
		a, err := nest.Parse(args[1:], "quiet")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "apps sync"))
		}
		if len(a.Pos) != 0 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl apps sync"))
		}
		text, terr := policyFileText(p)
		if terr != nil {
			return nil, terr
		}
		res, aerr := applyPolicyText(p, text, true)
		if aerr != nil {
			return nil, aerr
		}
		res["synced"] = true
		return res, nil
	case "apply":
		a, err := nest.Parse(args[1:], "force", "quiet", "stdin")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "apps apply"))
		}
		if len(a.Pos) != 0 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl apps apply --format json|text --stdin [--expected-revision SHA256] [--force]"))
		}
		if stdin == nil {
			return fail(errs.New(errs.CodeUsage, "apps apply requires stdin input (use --stdin)"))
		}
		format := a.Get("format", "json")
		data, rerr := io.ReadAll(io.LimitReader(stdin, 512<<10))
		if rerr != nil {
			return fail(errs.Wrap(errs.CodeUsage, rerr, "read apps apply stdin"))
		}
		var newText, expected string
		switch format {
		case "json":
			dec := json.NewDecoder(bytes.NewReader(data))
			dec.DisallowUnknownFields()
			var spec appsApplySpec
			if derr := dec.Decode(&spec); derr != nil {
				return fail(errs.New(errs.CodeUsage, "invalid apps apply JSON: %v", derr))
			}
			var trailing any
			if derr := dec.Decode(&trailing); derr != io.EOF {
				return fail(errs.New(errs.CodeUsage, "apps apply JSON has trailing data"))
			}
			text, terr := renderAppsSpec(spec)
			if terr != nil {
				return fail(terr)
			}
			newText = text
			expected = strings.TrimSpace(spec.ExpectedRevision)
		case "text":
			newText = string(data)
			expected = strings.TrimSpace(a.Get("expected-revision", ""))
		default:
			return fail(errs.New(errs.CodeUsage, "apps apply --format must be json or text"))
		}
		if flagRev := strings.TrimSpace(a.Get("expected-revision", "")); flagRev != "" {
			if expected != "" && expected != flagRev {
				return fail(errs.New(errs.CodeUsage, "conflicting expected_revision values"))
			}
			expected = flagRev
		}
		out, aerr := applyPolicyTextChecked(p, newText, a.Has("force"), expected)
		if aerr != nil {
			return nil, aerr
		}
		out["applied"] = true
		return out, nil
	default:
		return fail(errs.New(errs.CodeUsage, "unknown apps subcommand %q", args[0]))
	}
}

type appsApplyEntry struct {
	UserID  int    `json:"user_id"`
	Package string `json:"package"`
	Mode    string `json:"mode"`
}

type appsApplySpec struct {
	Mode             string           `json:"mode"`
	Entries          []appsApplyEntry `json:"entries"`
	ExpectedRevision string           `json:"expected_revision,omitempty"`
}

func policyRevision(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return fsx.SHA256Bytes(nil)
		}
		return ""
	}
	return fsx.SHA256Bytes(data)
}

// renderAppsSpec creates the canonical app-policy.conf text for a JSON draft.
// The schema directive (task #022b) and the mode are comments so the version
// and mode travel with the file; the entry lines keep the original
// "<user-id>:<package> <proxy|bypass>" format.
func renderAppsSpec(spec appsApplySpec) (string, error) {
	mode, err := apppolicy.NormalizePolicyMode(spec.Mode)
	if err != nil {
		return "", errs.New(errs.CodeValidate, "%v", err)
	}
	var b strings.Builder
	b.WriteString("# app-policy.conf — generated by `mihomoctl apps apply`\n")
	fmt.Fprintf(&b, "# app-policy-schema: %d\n", apppolicy.SchemaVersion)
	b.WriteString("# app-policy-mode: ")
	b.WriteString(mode)
	b.WriteByte('\n')
	seen := map[string]bool{}
	for _, e := range spec.Entries {
		if apppolicy.IsProtectedPackage(e.Package) {
			return "", errs.New(errs.CodeValidate, "protected package %s is managed automatically and cannot be edited", e.Package)
		}
		if verr := apppolicy.ValidateKey(e.UserID, e.Package); verr != nil {
			return "", errs.New(errs.CodeValidate, "%v", verr)
		}
		emode, merr := apppolicy.NormalizeMode(e.Mode)
		if merr != nil {
			return "", errs.New(errs.CodeValidate, "%v", merr)
		}
		key := fmt.Sprintf("%d:%s", e.UserID, e.Package)
		signature := key + "|" + emode
		if seen[signature] {
			return "", errs.New(errs.CodeValidate, "duplicate app policy key %s (%s)", key, emode)
		}
		seen[signature] = true
		fmt.Fprintf(&b, "%s %s\n", key, emode)
	}
	text := b.String()
	if _, perr := apppolicy.Parse(text); perr != nil {
		return "", errs.Wrap(errs.CodeValidate, perr, "invalid app policy draft")
	}
	return text, nil
}

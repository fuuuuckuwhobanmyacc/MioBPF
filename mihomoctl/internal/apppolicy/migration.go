// Task #022b (v3): app-policy.conf format migration to policy_schema 2.
//
// Schema 1 (legacy) is the original text format: free comments plus
// "<user-id>:<package> <proxy|bypass>" entry lines, with the optional
// "# app-policy-mode:" directive introduced by the explicit tri-state work.
// Schema 2 adds the "# app-policy-schema: 2" version directive so the format
// itself is declared on disk. Migration keeps every user per-app selection
// verbatim, drops the legacy exclusion rows that the automatic safety layers
// (platform critical set, telephony boundary, controller overlay, breaker/
// rescue fallbacks) have superseded, and records the migration explicitly
// (record file + one log line) so a dropped field is never silent.
//
// Rules enforced here:
//   - idempotent: a schema-2 file is a no-op (no rewrite, no new record);
//   - never corrupt: the policy file and the record are captured first and
//     restored together when any write fails, so a failed migration leaves
//     the original bytes intact and reports an error;
//   - future schemas (> SchemaVersion) are rejected with a clear error and
//     never guessed (Parse refuses them too).
package apppolicy

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/logx"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/store"
	"mihomoctl/internal/txn"
)

// SchemaVersion is the current on-disk policy_schema of app-policy.conf.
const SchemaVersion = 2

// schemaDirectiveRe matches the version directive line "# app-policy-schema: N".
var schemaDirectiveRe = regexp.MustCompile(`(?i)^#\s*app-policy-schema\s*:\s*(\S+)\s*$`)

// MigrationRecord is the persisted evidence of one app-policy.conf migration
// (cache/app-policy-migration.json). status/diagnose report it so the schema
// bump and every dropped legacy exclusion field stay visible after the fact.
type MigrationRecord struct {
	FromSchema int    `json:"from_schema"`
	ToSchema   int    `json:"to_schema"`
	MigratedAt string `json:"migrated_at"`
	// Mode is the effective mode at migration time (explicit or inferred);
	// migration never rewrites the mode directive, so this is bookkeeping.
	Mode string `json:"mode"`
	// DroppedEntries names the superseded exclusion rows that were dropped,
	// formatted "<user-id>:<package> <mode>", sorted for determinism.
	DroppedEntries []string `json:"dropped_entries,omitempty"`
	KeptEntries    int      `json:"kept_entries"`
}

// Summary builds the status/diagnose/init migration section. A nil record is
// "none" (this install never migrated: fresh schema-2 seed or already current);
// callers wrap corrupt-record errors into their own "unreadable" section.
func (r *MigrationRecord) Summary() map[string]any {
	if r == nil {
		return map[string]any{"state": "none"}
	}
	return map[string]any{
		"from_schema":     r.FromSchema,
		"to_schema":       r.ToSchema,
		"migrated_at":     r.MigratedAt,
		"mode":            r.Mode,
		"dropped_entries": r.DroppedEntries,
		"kept_entries":    r.KeptEntries,
	}
}

// LoadMigrationRecord reads the persisted migration record. A missing file is
// a nil record with no error (never migrated); a corrupt file is an error so
// status/diagnose degrade visibly instead of fabricating a record.
func LoadMigrationRecord(path string) (*MigrationRecord, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, errs.Wrap(errs.CodeCorrupt, err, "read app-policy migration record")
	}
	var rec MigrationRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return nil, errs.Wrap(errs.CodeCorrupt, err, "cache/app-policy-migration.json is corrupt")
	}
	return &rec, nil
}

// isLegacyExcludedPackage reports whether a policy-file entry is superseded by
// the automatic safety layers (task #022b): the telephony boundary packages
// (the static fallback set; dynamic role/service discovery covers the rest at
// runtime) and the controller overlay package. Such rows are Protected in
// Resolve and are never projected into include-uid/exclude-uid; the UIDs they
// name are covered by the platform critical set and the package-name boundary,
// so the rows are pure residue. Migration drops them with an explicit record.
// Dynamically discovered telephony packages are deliberately NOT in this set:
// they are device-specific and the static list cannot enumerate them; such
// rows stay inert (the boundary excludes them by package name anyway).
func isLegacyExcludedPackage(pkg string) bool {
	if IsProtectedPackage(pkg) {
		return true
	}
	for _, p := range StaticPhoneFallbackPackages {
		if pkg == p {
			return true
		}
	}
	return false
}

// MigrateFile migrates app-policy.conf from schema 1 to SchemaVersion.
//
// policyPath is the config fragment; recordPath receives the migration record;
// logPath (optional) receives one redacted evidence line. Returns a nil record
// when nothing was migrated (file missing, or already schema 2 — idempotent).
//
// Failure discipline: the content is parsed strictly first (invalid content or
// a future schema is rejected without touching the file); the policy file and
// the record are captured before writing; any write failure restores both, so
// the original bytes survive every failure path and the error is reported.
func MigrateFile(policyPath, recordPath, logPath string) (*MigrationRecord, error) {
	data, err := os.ReadFile(policyPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, errs.Wrap(errs.CodeInternal, err, "read app-policy.conf")
	}
	text := string(data)
	pol, perr := Parse(text)
	if perr != nil {
		// Corrupt content or a future schema: refuse, never touch the file.
		return nil, errs.Wrap(errs.CodeValidate, perr, "app-policy.conf cannot be migrated")
	}
	if pol.Schema >= SchemaVersion {
		return nil, nil // already schema 2: idempotent no-op
	}
	from := pol.Schema
	if from == 0 {
		from = 1 // no directive declared: legacy schema 1
	}
	kept, dropped, berr := buildMigratedText(text)
	if berr != nil {
		return nil, berr
	}
	// Sanity: the migrated text must parse as schema 2 with exactly the kept
	// entries, before anything is written.
	check, cerr := Parse(kept)
	if cerr != nil || check.Schema != SchemaVersion || len(check.Entries) != len(pol.Entries)-len(dropped) {
		return nil, errs.New(errs.CodeInternal, "internal: migrated app-policy.conf failed its sanity check")
	}
	rec := &MigrationRecord{
		FromSchema:     from,
		ToSchema:       SchemaVersion,
		MigratedAt:     time.Now().UTC().Format(time.RFC3339),
		Mode:           EffectiveMode(pol),
		DroppedEntries: dropped,
		KeptEntries:    len(pol.Entries) - len(dropped),
	}
	snap := txn.Capture(policyPath, recordPath)
	if werr := fsx.AtomicWriteFile(policyPath, []byte(kept), 0o600); werr != nil {
		_ = snap.Restore()
		return nil, errs.Wrap(errs.CodeInternal, werr, "write migrated app-policy.conf")
	}
	if serr := store.WriteJSON(recordPath, rec, 0o600); serr != nil {
		_ = snap.Restore()
		return nil, errs.Wrap(errs.CodeInternal, serr, "write app-policy migration record")
	}
	if logPath != "" {
		line := logx.Event("migration",
			"app-policy.conf migrated schema %d->%d: dropped %d legacy exclusion entries (%s); kept %d; mode=%s; record=%s",
			from, SchemaVersion, len(dropped), strings.Join(dropped, ", "), rec.KeptEntries, rec.Mode, recordPath)
		_ = logx.AppendLine(logPath, redact.String(line), logx.DefaultMaxBytes, logx.DefaultKeep)
	}
	return rec, nil
}

// buildMigratedText renders the schema-2 text: the version directive first,
// then every original line verbatim except the superseded exclusion rows.
// Comments and the (optional) mode directive are preserved untouched so the
// migration changes semantics nowhere except dropping inert legacy rows.
func buildMigratedText(text string) (string, []string, error) {
	pol, perr := Parse(text)
	if perr != nil {
		return "", nil, errs.Wrap(errs.CodeValidate, perr, "app-policy.conf cannot be migrated")
	}
	lines := strings.Split(strings.TrimRight(text, "\r\n"), "\n")
	droppedLines := map[int]bool{}
	dropped := []string{}
	for _, e := range pol.Entries {
		if !isLegacyExcludedPackage(e.Package) {
			continue
		}
		idx := e.Line - 1
		if idx < 0 || idx >= len(lines) {
			return "", nil, errs.New(errs.CodeInternal, "internal: migration line mapping failed")
		}
		droppedLines[idx] = true
		dropped = append(dropped, fmt.Sprintf("%d:%s %s", e.UserID, e.Package, e.Mode))
	}
	sort.Strings(dropped)
	kept := make([]string, 0, len(lines)+1)
	kept = append(kept, fmt.Sprintf("# app-policy-schema: %d", SchemaVersion))
	for i, line := range lines {
		if droppedLines[i] {
			continue
		}
		// An existing version directive (explicit "# app-policy-schema: 1") is
		// replaced by the new header line; user comments and the mode directive
		// are preserved untouched.
		if schemaDirectiveRe.MatchString(strings.TrimSpace(line)) {
			continue
		}
		kept = append(kept, line)
	}
	out := strings.Join(kept, "\n")
	if strings.TrimSpace(out) != "" {
		out += "\n"
	}
	return out, dropped, nil
}

// SchemaOrLegacy normalizes the declared schema for display: a file without
// the directive is legacy schema 1.
func (p *Policy) SchemaOrLegacy() int {
	if p == nil || p.Schema == 0 {
		return 1
	}
	return p.Schema
}

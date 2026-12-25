package apppolicy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// migration tests (task #022b): schema 1 -> 2 keeps user per-app choices,
// drops superseded legacy exclusion rows with explicit evidence, is idempotent,
// refuses future schemas, rolls back cleanly on failure, and degrades on
// corrupt content instead of touching the file.

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

const legacyPolicy = `# 分应用策略（唯一事实源）
# app-policy-mode: blacklist
0:com.example.reader bypass
0:com.android.phone bypass
0:com.android.providers.telephony bypass
0:com.miobpf.manager bypass
10:com.example.app proxy
`

func TestParseSchemaDirective(t *testing.T) {
	pol, err := Parse("# app-policy-schema: 2\n0:com.example.app proxy\n")
	if err != nil {
		t.Fatal(err)
	}
	if pol.Schema != 2 {
		t.Errorf("schema=%d", pol.Schema)
	}
	pol, err = Parse("# app-policy-schema: 1\n")
	if err != nil {
		t.Fatal(err)
	}
	if pol.Schema != 1 {
		t.Errorf("schema=%d", pol.Schema)
	}
	pol, err = Parse("0:com.example.app proxy\n")
	if err != nil {
		t.Fatal(err)
	}
	if pol.Schema != 0 {
		t.Errorf("missing directive must leave schema 0, got %d", pol.Schema)
	}
	if pol.SchemaOrLegacy() != 1 {
		t.Errorf("SchemaOrLegacy=%d", pol.SchemaOrLegacy())
	}
}

func TestParseSchemaDirectiveErrors(t *testing.T) {
	for _, tc := range []struct{ name, text, want string }{
		{"future schema", "# app-policy-schema: 3\n0:com.example.app proxy\n", "not supported"},
		{"huge future schema", "# app-policy-schema: 99\n", "not supported"},
		{"duplicate", "# app-policy-schema: 2\n# app-policy-schema: 2\n", "duplicate"},
		{"duplicate explicit 1", "# app-policy-schema: 1\n# app-policy-schema: 1\n", "duplicate"},
		{"non integer", "# app-policy-schema: abc\n", "positive integer"},
		{"zero", "# app-policy-schema: 0\n", "positive integer"},
		{"negative", "# app-policy-schema: -1\n", "positive integer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.text)
			if err == nil {
				t.Fatalf("expected parse error for %q", tc.name)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q lacks %q", err.Error(), tc.want)
			}
		})
	}
}

func TestMigrateLegacyKeepsUserEntriesDropsLegacyExcludes(t *testing.T) {
	dir := t.TempDir()
	policyPath := filepath.Join(dir, "app-policy.conf")
	recordPath := filepath.Join(dir, "cache", "app-policy-migration.json")
	logPath := filepath.Join(dir, "cache", "service.log")
	writeFile(t, policyPath, legacyPolicy)

	rec, err := MigrateFile(policyPath, recordPath, logPath)
	if err != nil {
		t.Fatal(err)
	}
	if rec == nil {
		t.Fatal("expected a migration record")
	}
	if rec.FromSchema != 1 || rec.ToSchema != SchemaVersion {
		t.Errorf("from/to=%d/%d", rec.FromSchema, rec.ToSchema)
	}
	if rec.MigratedAt == "" {
		t.Error("migrated_at must be recorded")
	}
	if rec.Mode != "blacklist" {
		t.Errorf("mode=%s", rec.Mode)
	}
	wantDropped := []string{"0:com.android.phone bypass", "0:com.android.providers.telephony bypass", "0:com.miobpf.manager bypass"}
	if strings.Join(rec.DroppedEntries, ",") != strings.Join(wantDropped, ",") {
		t.Errorf("dropped=%v want %v", rec.DroppedEntries, wantDropped)
	}
	if rec.KeptEntries != 2 {
		t.Errorf("kept=%d", rec.KeptEntries)
	}

	text := readFile(t, policyPath)
	if !strings.Contains(text, "# app-policy-schema: 2\n") {
		t.Errorf("migrated text lacks the schema directive:\n%s", text)
	}
	// User per-app choices are kept verbatim (including the original comments
	// and the mode directive — migration never rewrites them).
	for _, want := range []string{"0:com.example.reader bypass", "10:com.example.app proxy", "# app-policy-mode: blacklist", "# 分应用策略（唯一事实源）"} {
		if !strings.Contains(text, want) {
			t.Errorf("migrated text lost %q:\n%s", want, text)
		}
	}
	for _, gone := range wantDropped {
		if strings.Contains(text, gone) {
			t.Errorf("migrated text still carries superseded row %q:\n%s", gone, text)
		}
	}
	// The migrated file parses as schema 2 with exactly the kept entries.
	pol, err := ParseFile(policyPath)
	if err != nil {
		t.Fatal(err)
	}
	if pol.Schema != SchemaVersion || len(pol.Entries) != 2 {
		t.Errorf("parsed schema=%d entries=%d", pol.Schema, len(pol.Entries))
	}
	// Evidence: record file + one log line.
	onDisk, err := LoadMigrationRecord(recordPath)
	if err != nil || onDisk == nil {
		t.Fatalf("record not persisted: %v", err)
	}
	if onDisk.ToSchema != SchemaVersion || len(onDisk.DroppedEntries) != 3 {
		t.Errorf("on-disk record=%+v", onDisk)
	}
	logText := readFile(t, logPath)
	if !strings.Contains(logText, "migrated schema 1->2") || !strings.Contains(logText, "0:com.android.phone bypass") {
		t.Errorf("log line lacks the migration evidence:\n%s", logText)
	}
}

func TestMigrateIdempotent(t *testing.T) {
	dir := t.TempDir()
	policyPath := filepath.Join(dir, "app-policy.conf")
	recordPath := filepath.Join(dir, "cache", "app-policy-migration.json")
	writeFile(t, policyPath, legacyPolicy)

	if _, err := MigrateFile(policyPath, recordPath, ""); err != nil {
		t.Fatal(err)
	}
	after := readFile(t, policyPath)
	recAfter := readFile(t, recordPath)

	rec, err := MigrateFile(policyPath, recordPath, "")
	if err != nil {
		t.Fatal(err)
	}
	if rec != nil {
		t.Errorf("second migration must be a no-op, got %+v", rec)
	}
	if readFile(t, policyPath) != after {
		t.Error("policy bytes changed on the second migration")
	}
	if readFile(t, recordPath) != recAfter {
		t.Error("record was rewritten on the second migration")
	}
}

func TestMigrateExplicitSchema1AndInference(t *testing.T) {
	dir := t.TempDir()
	// Explicit schema 1 directive migrates like a missing one.
	p1 := filepath.Join(dir, "explicit.conf")
	writeFile(t, p1, "# app-policy-schema: 1\n0:com.example.app proxy\n")
	rec, err := MigrateFile(p1, filepath.Join(dir, "r1.json"), "")
	if err != nil || rec == nil || rec.FromSchema != 1 {
		t.Fatalf("explicit schema 1: rec=%v err=%v", rec, err)
	}
	if rec.Mode != "whitelist" {
		t.Errorf("inferred mode=%s", rec.Mode)
	}
	// No mode directive is added: inference semantics stay untouched.
	if strings.Contains(readFile(t, p1), "# app-policy-mode:") {
		t.Error("migration must not write a mode directive")
	}
	// Schema 2 file with no entries: migration is a no-op.
	p2 := filepath.Join(dir, "current.conf")
	writeFile(t, p2, "# app-policy-schema: 2\n# app-policy-mode: off\n")
	rec, err = MigrateFile(p2, filepath.Join(dir, "r2.json"), "")
	if err != nil || rec != nil {
		t.Fatalf("schema 2 must be a no-op: rec=%v err=%v", rec, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "r2.json")); !os.IsNotExist(err) {
		t.Error("no-op migration must not create a record")
	}
}

func TestMigrateRejectsFutureSchemaUntouched(t *testing.T) {
	dir := t.TempDir()
	policyPath := filepath.Join(dir, "app-policy.conf")
	recordPath := filepath.Join(dir, "cache", "app-policy-migration.json")
	content := "# app-policy-schema: 3\n0:com.example.app proxy\n"
	writeFile(t, policyPath, content)

	rec, err := MigrateFile(policyPath, recordPath, "")
	if err == nil {
		t.Fatal("future schema must be rejected")
	}
	if rec != nil {
		t.Error("rejection must not produce a record")
	}
	if !strings.Contains(err.Error(), "not supported") {
		t.Errorf("error lacks the explicit reason: %v", err)
	}
	if readFile(t, policyPath) != content {
		t.Error("rejected file was modified")
	}
	if _, err := os.Stat(recordPath); !os.IsNotExist(err) {
		t.Error("rejected migration must not write a record")
	}
}

func TestMigrateRollbackOnRecordFailure(t *testing.T) {
	dir := t.TempDir()
	policyPath := filepath.Join(dir, "app-policy.conf")
	writeFile(t, policyPath, legacyPolicy)
	// A record path whose parent is a regular file cannot be created: the
	// record write fails after the policy write, so both must roll back.
	blocker := filepath.Join(dir, "blocker")
	writeFile(t, blocker, "not a directory")
	recordPath := filepath.Join(blocker, "app-policy-migration.json")

	before := readFile(t, policyPath)
	rec, err := MigrateFile(policyPath, recordPath, "")
	if err == nil {
		t.Fatal("record write failure must be reported")
	}
	if rec != nil {
		t.Error("failed migration must not return a record")
	}
	if readFile(t, policyPath) != before {
		t.Error("failed migration corrupted the original policy file")
	}
	// The blocker file itself is untouched.
	if readFile(t, blocker) != "not a directory" {
		t.Error("failed migration touched unrelated files")
	}
}

func TestMigrateCorruptContentRefused(t *testing.T) {
	dir := t.TempDir()
	policyPath := filepath.Join(dir, "app-policy.conf")
	recordPath := filepath.Join(dir, "cache", "app-policy-migration.json")
	content := "0:com.example.app proxy extra-field\n" // not a valid entry line
	writeFile(t, policyPath, content)

	rec, err := MigrateFile(policyPath, recordPath, "")
	if err == nil {
		t.Fatal("corrupt content must be refused")
	}
	if rec != nil {
		t.Error("refusal must not produce a record")
	}
	if readFile(t, policyPath) != content {
		t.Error("corrupt file was modified")
	}
	if _, err := os.Stat(recordPath); !os.IsNotExist(err) {
		t.Error("refusal must not write a record")
	}
}

func TestMigrateEmptyFileBecomesSchema2(t *testing.T) {
	dir := t.TempDir()
	policyPath := filepath.Join(dir, "app-policy.conf")
	recordPath := filepath.Join(dir, "cache", "app-policy-migration.json")
	writeFile(t, policyPath, "")

	rec, err := MigrateFile(policyPath, recordPath, "")
	if err != nil || rec == nil {
		t.Fatalf("empty legacy file must migrate: rec=%v err=%v", rec, err)
	}
	if rec.KeptEntries != 0 || len(rec.DroppedEntries) != 0 || rec.Mode != "off" {
		t.Errorf("rec=%+v", rec)
	}
	pol, err := ParseFile(policyPath)
	if err != nil || pol.Schema != SchemaVersion || len(pol.Entries) != 0 {
		t.Errorf("migrated empty file: schema=%d err=%v", pol.Schema, err)
	}
}

func TestMigrateMissingFileNoOp(t *testing.T) {
	dir := t.TempDir()
	rec, err := MigrateFile(filepath.Join(dir, "missing.conf"), filepath.Join(dir, "rec.json"), "")
	if err != nil || rec != nil {
		t.Fatalf("missing file must be a no-op: rec=%v err=%v", rec, err)
	}
}

func TestLoadMigrationRecordMissingAndCorrupt(t *testing.T) {
	dir := t.TempDir()
	rec, err := LoadMigrationRecord(filepath.Join(dir, "missing.json"))
	if err != nil || rec != nil {
		t.Fatalf("missing record: rec=%v err=%v", rec, err)
	}
	corruptPath := filepath.Join(dir, "corrupt.json")
	writeFile(t, corruptPath, "{not json")
	if _, err := LoadMigrationRecord(corruptPath); err == nil {
		t.Fatal("corrupt record must be an error, not a fabricated record")
	}
	if got := (*MigrationRecord)(nil).Summary(); got["state"] != "none" {
		t.Errorf("nil summary=%v", got)
	}
}

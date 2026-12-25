package configx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mihomoctl/internal/apppolicy"
	"mihomoctl/internal/paths"
)

// commitTestPaths builds an isolated data layout with a pre-existing runtime
// config, backup, revisions file and a snapshot at generation 3, so both the
// success path (generation bump) and the failure path (full rollback) are
// observable.
func commitTestPaths(t *testing.T) paths.Paths {
	t.Helper()
	root := t.TempDir()
	p := paths.Paths{
		ModuleDir:  filepath.Join(root, "module"),
		DataDir:    filepath.Join(root, "data"),
		RuntimeDir: filepath.Join(root, "runtime"),
	}
	if err := os.MkdirAll(filepath.Join(p.DataDir, "runtime"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(p.CacheDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.RuntimeConfig(), []byte("runtime-old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.RuntimeConfigBak(), []byte("runtime-bak"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.RevisionsFile(), []byte(`{"schema":1,"files":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	prev := &apppolicy.Snapshot{
		GeneratedAt: "2026-01-01T00:00:00Z",
		Generation:  3,
		Mode:        "blacklist",
		Effective: []apppolicy.EffectiveExclude{
			{Kind: "uid", UID: 1000, Layer: apppolicy.LayerCriticalAID, Reason: "previous generation"},
		},
	}
	if err := apppolicy.SaveSnapshot(p.AppPolicySnapshot(), prev); err != nil {
		t.Fatal(err)
	}
	return p
}

// Task #020 (C4/C5): a mid-transaction failure must restore every captured
// file — runtime config, backup, node index, revisions, and the snapshot with
// its generation — so a failed commit never leaves a half-switched
// runtime/snapshot pair.
func TestCommitRollbackRestoresFullSnapshot(t *testing.T) {
	p := commitTestPaths(t)
	orig := commitPublish
	defer func() { commitPublish = orig }()
	commitPublish = func(p paths.Paths, b *BuildResult) error {
		// Simulate a partial publish: the runtime config, the node index and
		// the snapshot (with the bumped generation) are already overwritten
		// when the transaction fails.
		if err := os.WriteFile(p.RuntimeConfig(), []byte("runtime-new-partial"), 0o600); err != nil {
			return err
		}
		if err := os.WriteFile(p.NodesIndex(), []byte(`{"schema":2}`), 0o644); err != nil {
			return err
		}
		partial := apppolicy.SnapshotFrom(&apppolicy.Resolution{Mode: "whitelist"}, b.SHA256)
		partial.Generation = 4
		if err := apppolicy.SaveSnapshot(p.AppPolicySnapshot(), partial); err != nil {
			return err
		}
		return errors.New("injected failure")
	}
	b := &BuildResult{Bytes: []byte("runtime-new"), SHA256: "sha-new"}
	err := Commit(p, b)
	if err == nil || !strings.Contains(err.Error(), "injected failure") {
		t.Fatalf("Commit err = %v, want the injected failure", err)
	}
	if got, rerr := os.ReadFile(p.RuntimeConfig()); rerr != nil || string(got) != "runtime-old" {
		t.Fatalf("runtime config after rollback = %q (%v), want runtime-old", got, rerr)
	}
	if got, rerr := os.ReadFile(p.RuntimeConfigBak()); rerr != nil || string(got) != "runtime-bak" {
		t.Fatalf("backup after rollback = %q (%v), want runtime-bak", got, rerr)
	}
	if got, rerr := os.ReadFile(p.RevisionsFile()); rerr != nil || string(got) != `{"schema":1,"files":{}}` {
		t.Fatalf("revisions after rollback = %q (%v), want the pre-commit content", got, rerr)
	}
	if _, serr := os.Stat(p.NodesIndex()); !os.IsNotExist(serr) {
		t.Fatalf("nodes index must be removed after rollback (it did not exist before), stat err = %v", serr)
	}
	got, lerr := apppolicy.LoadSnapshot(p.AppPolicySnapshot())
	if lerr != nil {
		t.Fatalf("snapshot after rollback: %v", lerr)
	}
	if got.Generation != 3 {
		t.Fatalf("snapshot generation after rollback = %d, want 3 (previous generation)", got.Generation)
	}
	if got.Mode != "blacklist" || len(got.Effective) != 1 || got.Effective[0].UID != 1000 {
		t.Fatalf("snapshot after rollback = %+v, want the previous excludes", got)
	}
}

// Task #020 (C3): a successful commit publishes the new runtime config and
// bumps the snapshot generation together with the new excludes.
func TestCommitBumpsSnapshotGeneration(t *testing.T) {
	p := commitTestPaths(t)
	b := &BuildResult{
		Merged:    map[string]any{"proxies": []any{map[string]any{"name": "n1", "type": "ss"}}},
		Bytes:     []byte("runtime-new"),
		SHA256:    "sha-new",
		AppPolicy: &apppolicy.Resolution{Mode: "blacklist", ExcludeUID: []uint32{1000, 1001}},
	}
	if err := Commit(p, b); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if got, rerr := os.ReadFile(p.RuntimeConfig()); rerr != nil || string(got) != "runtime-new" {
		t.Fatalf("runtime config = %q (%v), want runtime-new", got, rerr)
	}
	if got, rerr := os.ReadFile(p.RuntimeConfigBak()); rerr != nil || string(got) != "runtime-old" {
		t.Fatalf("backup = %q (%v), want the pre-commit runtime", got, rerr)
	}
	if _, serr := os.Stat(p.NodesIndex()); serr != nil {
		t.Fatalf("nodes index must exist after commit: %v", serr)
	}
	got, lerr := apppolicy.LoadSnapshot(p.AppPolicySnapshot())
	if lerr != nil {
		t.Fatalf("LoadSnapshot: %v", lerr)
	}
	if got.Generation != 4 {
		t.Fatalf("snapshot generation = %d, want 4 (previous + 1)", got.Generation)
	}
	if got.Mode != "blacklist" || got.RuntimeSHA256 != "sha-new" {
		t.Fatalf("snapshot = %+v, want the new resolution", got)
	}
}

package cmd

import (
	"encoding/json"
	"os"
	"testing"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/nodesx"
	"mihomoctl/internal/paths"
)

func nodesListTestPaths(t *testing.T) paths.Paths {
	t.Helper()
	root := t.TempDir()
	t.Setenv("MIHOMO_DEV_ROOT", root)
	t.Setenv("MIHOMO_MODULE_DIR", "")
	t.Setenv("MIHOMO_DATA_DIR", "")
	t.Setenv("MIHOMO_RUNTIME_DIR", "")
	p := paths.Load()
	if err := p.EnsureDataDirs(); err != nil {
		t.Fatalf("EnsureDataDirs: %v", err)
	}
	return p
}

func decodeNodesList(t *testing.T, val any) struct {
	OK          bool                   `json:"ok"`
	Groups      []nodesx.Group         `json:"groups"`
	Nodes       map[string]nodesx.Node `json:"nodes"`
	EmptyReason string                 `json:"empty_reason"`
} {
	t.Helper()
	raw, err := json.Marshal(val)
	if err != nil {
		t.Fatalf("marshal nodes list result: %v", err)
	}
	var out struct {
		OK          bool                   `json:"ok"`
		Groups      []nodesx.Group         `json:"groups"`
		Nodes       map[string]nodesx.Node `json:"nodes"`
		EmptyReason string                 `json:"empty_reason"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal nodes list result: %v", err)
	}
	return out
}

func TestNodesListNoSubscriptionsMissingIndexReturnsEmpty(t *testing.T) {
	p := nodesListTestPaths(t)
	val, err := cmdNodes([]string{"list"})
	if err != nil {
		t.Fatalf("nodes list with no subscriptions/index = %v, want empty success", err)
	}
	got := decodeNodesList(t, val)
	if !got.OK || got.EmptyReason != "no_subscriptions" {
		t.Fatalf("nodes list result ok=%v empty_reason=%q, want ok=true empty_reason=no_subscriptions", got.OK, got.EmptyReason)
	}
	if got.Groups == nil || len(got.Groups) != 0 {
		t.Fatalf("groups = %#v, want non-nil empty slice", got.Groups)
	}
	if got.Nodes == nil || len(got.Nodes) != 0 {
		t.Fatalf("nodes = %#v, want non-nil empty map", got.Nodes)
	}
	if _, err := os.Stat(p.NodesIndex()); !os.IsNotExist(err) {
		t.Fatalf("nodes list unexpectedly created %s: %v", p.NodesIndex(), err)
	}

	// A filtered lookup must stay a real error: only plain list is the
	// controller's normal empty state.
	_, err = cmdNodes([]string{"list", "--group", "PROXY"})
	if code, _, _ := ErrorInfo(err); code != errs.CodeNodesIndexMissing {
		t.Fatalf("filtered nodes list code=%q err=%v, want %s", code, err, errs.CodeNodesIndexMissing)
	}
}

func TestNodesListSubscriptionsWithMissingIndexReturnsIndexMissing(t *testing.T) {
	p := nodesListTestPaths(t)
	meta := `{"schema":2,"subscriptions":{"sub-a":{"name":"sub-a","source_type":"remote","url":"https://example.invalid/sub"}}}`
	if err := os.WriteFile(p.SubMeta(), []byte(meta), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := cmdNodes([]string{"list"})
	if err == nil {
		t.Fatal("nodes list with subscriptions and missing index = nil error, want nodes_index_missing")
	}
	code, msg, _ := ErrorInfo(err)
	if code != errs.CodeNodesIndexMissing {
		t.Fatalf("code=%q msg=%q, want %s", code, msg, errs.CodeNodesIndexMissing)
	}
}

func TestNodesListCorruptIndexRemainsCorruptData(t *testing.T) {
	p := nodesListTestPaths(t)
	if err := os.WriteFile(p.NodesIndex(), []byte("{not-json"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := cmdNodes([]string{"list"})
	if err == nil {
		t.Fatal("nodes list with corrupt index = nil error, want corrupt_data")
	}
	code, msg, _ := ErrorInfo(err)
	if code != errs.CodeCorrupt {
		t.Fatalf("code=%q msg=%q, want %s", code, msg, errs.CodeCorrupt)
	}
}

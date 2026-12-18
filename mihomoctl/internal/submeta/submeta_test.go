package submeta

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"mihomoctl/internal/paths"
)

func TestLoadMissingMeta(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	st, present, err := Load(p)
	if err != nil {
		t.Fatalf("Load missing: %v", err)
	}
	if present || len(st.Subscriptions) != 0 {
		t.Fatalf("missing meta: present=%v subscriptions=%v", present, st.Subscriptions)
	}
}

func TestLoadEnabledFlagsAndSortedNames(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	if err := os.MkdirAll(filepath.Dir(p.SubMeta()), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{
  "schema": 1,
  "subscriptions": {
    "b": {"name": "b", "enabled": false, "source": "https://example.invalid/b"},
    "a": {"name": "a", "enabled": true, "source": "https://example.invalid/a"}
  }
}`
	if err := os.WriteFile(p.SubMeta(), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	st, present, err := Load(p)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !present || !st.Subscriptions["a"].Enabled || st.Subscriptions["b"].Enabled {
		t.Fatalf("enabled flags wrong: %+v", st.Subscriptions)
	}
	if got, want := st.Names(), []string{"a", "b"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Names = %v, want %v", got, want)
	}
}

func TestLoadCorruptMeta(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	if err := os.MkdirAll(filepath.Dir(p.SubMeta()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.SubMeta(), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	st, present, err := Load(p)
	if err == nil || !present || st != nil {
		t.Fatalf("corrupt meta: st=%v present=%v err=%v", st, present, err)
	}
}

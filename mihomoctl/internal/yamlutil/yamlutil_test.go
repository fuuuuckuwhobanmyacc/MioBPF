package yamlutil

import (
	"strings"
	"testing"
)

func TestMapSetPreservesCommentsAndOrder(t *testing.T) {
	src := `# top comment
proxy-groups:
  # keep me group
  - name: PROXY   # inline name
    type: select
    proxies:
      - SMART
      - DIRECT
    # comment on default
    default-selected: DIRECT   # inline default
    filter: "kw"
`
	doc, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	root, err := Root(doc)
	if err != nil {
		t.Fatal(err)
	}
	g := FindGroup(root, "PROXY")
	if g == nil {
		t.Fatal("group not found")
	}
	MapSet(g, "default-selected", StrNode("SMART"))
	out, err := Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, must := range []string{"# top comment", "# keep me group", "# comment on default", "default-selected: SMART", "filter: \"kw\"", "- SMART", "- DIRECT"} {
		if !strings.Contains(s, must) {
			t.Errorf("output missing %q:\n%s", must, s)
		}
	}
	if strings.Contains(s, "default-selected: DIRECT") {
		t.Errorf("old value still present:\n%s", s)
	}
	// Key order: default-selected must still precede filter.
	if strings.Index(s, "default-selected") > strings.Index(s, "filter:") {
		t.Errorf("key order changed:\n%s", s)
	}
}

func TestMarshalUsesTwoSpaceIndent(t *testing.T) {
	doc, err := Parse([]byte("a:\n  b:\n    - c\n"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(out), "a:\n  b:\n    - c\n"; got != want {
		t.Fatalf("Marshal indent mismatch:\n got %q\nwant %q", got, want)
	}
}

func TestSequenceHelpers(t *testing.T) {
	seq := StrSeq([]string{"a", "b"})
	if !SeqAppendUnique(seq, "c") || SeqAppendUnique(seq, "b") {
		t.Fatal("append unique semantics broken")
	}
	if !SeqContains(seq, "c") || len(seq.Content) != 3 {
		t.Fatal("unexpected seq content")
	}
	if !SeqRemove(seq, "b") || SeqContains(seq, "b") {
		t.Fatal("remove failed")
	}
	if got := SeqToStr(seq); len(got) != 2 || got[0] != "a" || got[1] != "c" {
		t.Fatalf("unexpected seq: %v", got)
	}
}

func TestMapEnsureCreatesNested(t *testing.T) {
	doc, _ := Parse([]byte("listeners:\n  - type: ebpf\n"))
	root, _ := Root(doc)
	l := FindListener(root, "ebpf")
	m := MapEnsure(l, "shared")
	seq := SeqEnsure(m, "interface")
	SeqAppendUnique(seq, "swlan0")
	out, _ := Marshal(doc)
	if !strings.Contains(string(out), "swlan0") || !strings.Contains(string(out), "shared:") {
		t.Fatalf("unexpected:\n%s", out)
	}
}

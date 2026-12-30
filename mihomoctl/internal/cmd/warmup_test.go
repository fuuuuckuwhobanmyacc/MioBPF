package cmd

import (
	"errors"
	"testing"
)

func TestResolveWarmupTarget(t *testing.T) {
	groups := map[string]string{
		"SubGroup": "node-a",
		"Outer":    "SubGroup",
		"Loop":     "Loop",
		"Empty":    "",
	}
	fetch := func(name string) (string, bool, error) {
		now, isGroup := groups[name]
		return now, isGroup, nil
	}
	cases := []struct{ selected, want string }{
		{"node-a", "node-a"},
		{"SubGroup", "node-a"},
		{"Outer", "node-a"},
		{"Smart · sub1", ""},
		{"SMART", ""},
		{"", ""},
		{"Loop", ""},
		{"Empty", ""},
	}
	for _, c := range cases {
		got, err := resolveWarmupTarget(c.selected, fetch)
		if err != nil {
			t.Fatalf("resolve %q: %v", c.selected, err)
		}
		if got != c.want {
			t.Errorf("resolve %q = %q, want %q", c.selected, got, c.want)
		}
	}
}

func TestResolveWarmupTargetFetchError(t *testing.T) {
	fetch := func(string) (string, bool, error) { return "", false, errors.New("boom") }
	if _, err := resolveWarmupTarget("node-a", fetch); err == nil {
		t.Fatal("fetch error should propagate")
	}
}

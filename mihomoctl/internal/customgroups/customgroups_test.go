package customgroups

import "testing"

func TestNormalizeValid(t *testing.T) {
	groups, err := Normalize([]Group{
		{ID: "grp1", Name: "Media", Enabled: true, Members: []string{"PROXY", "Smart · sub1", "[sub1] JP-01"}},
		{ID: "grp2", Name: "All", Enabled: true, Members: []string{MemberAll, "PROXY"}},
	}, nil)
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if len(groups) != 2 {
		t.Fatalf("want 2 groups, got %d", len(groups))
	}
}

func TestNormalizeRejects(t *testing.T) {
	cases := []struct {
		name  string
		group Group
	}{
		{"reserved", Group{ID: "grp1", Name: "AI", Enabled: true, Members: []string{"PROXY"}}},
		{"direct member", Group{ID: "grp1", Name: "X", Enabled: true, Members: []string{"DIRECT"}}},
		{"self member", Group{ID: "grp1", Name: "X", Enabled: true, Members: []string{"X"}}},
		{"empty members", Group{ID: "grp1", Name: "X", Enabled: true}},
		{"all mixed with node", Group{ID: "grp1", Name: "X", Enabled: true, Members: []string{MemberAll, "[s] n1"}}},
		{"comma name", Group{ID: "grp1", Name: "A,B", Enabled: true, Members: []string{"PROXY"}}},
		{"smart prefix", Group{ID: "grp1", Name: "Smart · x", Enabled: true, Members: []string{"PROXY"}}},
	}
	for _, tc := range cases {
		if _, err := Normalize([]Group{tc.group}, nil); err == nil {
			t.Errorf("%s: expected error", tc.name)
		}
	}
	if _, err := Normalize([]Group{
		{ID: "grp1", Name: "X", Enabled: true, Members: []string{"PROXY"}},
		{ID: "grp2", Name: "X", Enabled: true, Members: []string{"PROXY"}},
	}, nil); err == nil {
		t.Error("duplicate name: expected error")
	}
	if _, err := Normalize([]Group{
		{ID: "grp1", Name: "sub1", Enabled: true, Members: []string{"PROXY"}},
	}, map[string]bool{"sub1": true}); err == nil {
		t.Error("reserved subscription name: expected error")
	}
}

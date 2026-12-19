package proc

import "testing"

func TestStatIsZombie(t *testing.T) {
	cases := []struct {
		stat string
		want bool
	}{
		{"123 (mihomo) Z 1 2 3", true},
		{"123 (mihomo) S 1 2 3", false},
		{"123 (comm with ) paren) X 1", true},
		{"123 (zombie-like ) name) S 1", false},
		{"no closing paren", false},
		{"", false},
	}
	for _, c := range cases {
		if got := statIsZombie([]byte(c.stat)); got != c.want {
			t.Errorf("statIsZombie(%q) = %v, want %v", c.stat, got, c.want)
		}
	}
}

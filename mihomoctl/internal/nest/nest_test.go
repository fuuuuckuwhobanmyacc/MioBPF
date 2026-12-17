package nest

import "testing"

func TestParseInterleaved(t *testing.T) {
	a, err := Parse([]string{"sub", "add", "--interval", "12", "--header", "A: 1", "name", "--header=B: 2", "url", "--force"}, "quiet", "force")
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Pos) != 4 || a.Pos[0] != "sub" || a.Pos[1] != "add" || a.Pos[2] != "name" || a.Pos[3] != "url" {
		t.Fatalf("pos=%v", a.Pos)
	}
	dash, _ := Parse([]string{"x", "--", "-notflag"}, "quiet")
	if len(dash.Pos) != 2 || dash.Pos[1] != "-notflag" {
		t.Fatalf("-- parsing wrong: %v", dash.Pos)
	}
	if a.Get("interval", "") != "12" || !a.Has("force") || a.Has("quiet") {
		t.Fatalf("flags wrong")
	}
	if got := a.All("header"); len(got) != 2 || got[0] != "A: 1" || got[1] != "B: 2" {
		t.Fatalf("headers=%v", got)
	}
	if _, err := Parse([]string{"--sha256"}, "quiet"); err == nil {
		t.Fatal("missing value accepted")
	}
	b, _ := Parse([]string{"--force=false", "x"}, "force")
	if b.Has("force") {
		t.Fatal("--force=false should be false")
	}
}

package cmd

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/nest"
)

func headersFlagsArgs(t *testing.T) *nest.Args {
	t.Helper()
	a, err := nest.Parse([]string{"--headers-stdin"}, "headers-stdin")
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestParseHeadersFlagsUsesProvidedReader(t *testing.T) {
	headers, set, err := parseHeadersFlags(headersFlagsArgs(t), strings.NewReader("User-Agent: agent-a\nX-Token: abc"))
	if err != nil {
		t.Fatal(err)
	}
	if !set || headers["User-Agent"] != "agent-a" || headers["X-Token"] != "abc" {
		t.Fatalf("headers = %#v set=%v", headers, set)
	}
}

func TestParseHeadersFlagsRejectsNilStdin(t *testing.T) {
	_, _, err := parseHeadersFlags(headersFlagsArgs(t), nil)
	e, ok := err.(*errs.Error)
	if !ok || e.Code != errs.CodeUsage || !strings.Contains(e.Message, "requires stdin input") {
		t.Fatalf("nil stdin error = %#v, want usage error about stdin input", err)
	}
}

func TestParseHeadersFlagsConcurrentReadersDoNotCrossTalk(t *testing.T) {
	const n = 8
	args := headersFlagsArgs(t)
	var wg sync.WaitGroup
	problems := make(chan string, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			want := fmt.Sprintf("agent-%d", i)
			headers, set, err := parseHeadersFlags(args, strings.NewReader("User-Agent: "+want+"\n"))
			if err != nil {
				problems <- fmt.Sprintf("goroutine %d: %v", i, err)
				return
			}
			if !set || headers["User-Agent"] != want {
				problems <- fmt.Sprintf("goroutine %d got %#v, want %q", i, headers["User-Agent"], want)
			}
		}(i)
	}
	wg.Wait()
	close(problems)
	for p := range problems {
		t.Error(p)
	}
}

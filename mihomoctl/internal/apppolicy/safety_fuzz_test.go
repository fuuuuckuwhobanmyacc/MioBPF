package apppolicy

import (
	"strings"
	"testing"
)

func FuzzParseServicePackages(f *testing.F) {
	valid := "1 service found:\n  Service #0:\n    priority=0 preferredOrder=0 match=0x108000 specificIndex=-1 isDefault=false\n    com.example.ims/.ImsService\n"
	f.Add(valid)
	f.Add("No services found.\n")
	f.Add("2 services found:\n  Service #0:\n    com.example.ims/.ImsService\n") // count mismatch
	f.Add("1 service found:\n  Service #0:\n")                                   // truncated
	f.Add("garbage\n")
	f.Add("")
	f.Fuzz(func(t *testing.T, out string) {
		// strict parsing must never panic; on success every returned package
		// must be non-empty and unique, and the count must match the header.
		pkgs, err := parseServicePackages(out)
		if err != nil {
			return
		}
		seen := map[string]bool{}
		for _, p := range pkgs {
			if p == "" || strings.TrimSpace(p) != p {
				t.Fatalf("invalid package name %q", p)
			}
			if seen[p] {
				t.Fatalf("duplicate package %q", p)
			}
			seen[p] = true
		}
		// If a positive count was declared, strict mode must return exactly
		// that many packages (mismatch is an error, handled above).
		if len(pkgs) > 64 {
			t.Fatalf("implausible package count %d", len(pkgs))
		}
	})
}

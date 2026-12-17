package rulesx

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateMRS(t *testing.T) {
	real, err := os.ReadFile(filepath.Join("..", "..", "..", "module", "defaults", "cn_ip.mrs"))
	if err != nil {
		t.Skipf("baseline ruleset not available: %v", err)
	}
	if err := ValidateMRS(real); err != nil {
		t.Fatalf("real baseline rejected: %v", err)
	}
	for _, bad := range [][]byte{
		nil,
		[]byte("<html><body>error</body></html>"),
		make([]byte, 128), // zeros
	} {
		if err := ValidateMRS(bad); err == nil {
			t.Errorf("bad payload accepted (%d bytes)", len(bad))
		}
	}
}

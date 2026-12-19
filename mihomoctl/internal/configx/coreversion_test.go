package configx

import (
	"path/filepath"
	"testing"
)

func TestCoreVersionCacheKeyIncludesPathSizeAndModTime(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "mihomo")
	storeCoreVersionCache(bin, 100, 123456789, "Mihomo Meta v1.0")

	if got, ok := lookupCoreVersionCache(bin, 100, 123456789); !ok || got != "Mihomo Meta v1.0" {
		t.Fatalf("cache hit = %q, %v; want stored version", got, ok)
	}
	if _, ok := lookupCoreVersionCache(bin, 101, 123456789); ok {
		t.Error("size change must miss the cache")
	}
	if _, ok := lookupCoreVersionCache(bin, 100, 123456790); ok {
		t.Error("mtime change must miss the cache")
	}
	if _, ok := lookupCoreVersionCache(bin+"-other", 100, 123456789); ok {
		t.Error("different path must miss the cache")
	}
}

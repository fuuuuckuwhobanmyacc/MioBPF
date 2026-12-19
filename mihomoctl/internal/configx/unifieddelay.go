package configx

import (
	"os"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/yamlutil"
)

// EnsureUnifiedDelayFragment adds unified-delay: true to an existing base.yaml
// only when the key is absent. A user-specified value (including an explicit
// false) is never overwritten. Returns true when the fragment was modified.
func EnsureUnifiedDelayFragment(p paths.Paths) (bool, error) {
	path := p.ConfigFragment("base.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		return false, errs.Wrap(errs.CodeInternal, err, "read config/base.yaml")
	}
	doc, err := yamlutil.Parse(data)
	if err != nil {
		return false, errs.Wrap(errs.CodeCorrupt, err, "config/base.yaml is corrupt")
	}
	root, err := yamlutil.Root(doc)
	if err != nil {
		return false, errs.Wrap(errs.CodeCorrupt, err, "config/base.yaml is corrupt")
	}
	if yamlutil.MapGet(root, "unified-delay") != nil {
		return false, nil
	}
	yamlutil.MapSet(root, "unified-delay", yamlutil.BoolNode(true))
	out, err := yamlutil.Marshal(doc)
	if err != nil {
		return false, errs.Wrap(errs.CodeInternal, err, "marshal config/base.yaml")
	}
	if err := fsx.AtomicWriteFile(path, out, 0o600); err != nil {
		return false, errs.Wrap(errs.CodeInternal, err, "write config/base.yaml")
	}
	return true, nil
}

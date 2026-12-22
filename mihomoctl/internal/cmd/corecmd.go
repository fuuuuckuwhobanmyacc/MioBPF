package cmd

import (
	"mihomoctl/internal/corex"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/nest"
	"mihomoctl/internal/paths"
)

func cmdCore(args []string) (any, error) {
	if len(args) == 0 || args[0] != "status" {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl core status"))
	}
	if _, err := nest.Parse(args[1:], "quiet"); err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "core status"))
	}
	p := paths.Load()
	return obj(map[string]any{"status": corex.StatusOf(p)}), nil
}

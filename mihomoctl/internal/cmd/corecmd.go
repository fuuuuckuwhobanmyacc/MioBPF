package cmd

import (
	"mihomoctl/internal/corex"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/nest"
	"mihomoctl/internal/paths"
)

func cmdCore(args []string) (any, error) {
	if len(args) == 0 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl core status | core update [url|local-path] [--sha256 HEX] | core rollback"))
	}
	p := paths.Load()
	switch args[0] {
	case "status":
		if _, err := nest.Parse(args[1:], "quiet"); err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "core status"))
		}
		return obj(map[string]any{"status": corex.StatusOf(p)}), nil
	case "update":
		a, err := nest.Parse(args[1:], "quiet")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "core update"))
		}
		if len(a.Pos) > 1 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl core update [url|local-path] [--sha256 HEX]"))
		}
		src := ""
		if len(a.Pos) == 1 {
			src = a.Pos[0]
		}
		res, uerr := corex.Update(p, corex.UpdateOptions{Source: src, SHA256: a.Get("sha256", "")})
		if uerr != nil {
			msg := uerr.Error()
			if res != nil && res.Message != "" {
				msg = res.Message
			}
			code := errs.CodeFetch
			if e, ok := uerr.(*errs.Error); ok {
				code = e.Code
			}
			return fail(errs.New(code, "%s", msg))
		}
		return obj(map[string]any{"result": res}), nil
	case "rollback":
		if _, err := nest.Parse(args[1:], "quiet"); err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "core rollback"))
		}
		res, rerr := corex.Rollback(p)
		if rerr != nil {
			msg := rerr.Error()
			if res != nil && res.Message != "" {
				msg = res.Message
			}
			return fail(errs.New("core_rollback_failed", "%s", msg))
		}
		return obj(map[string]any{"result": res}), nil
	default:
		return fail(errs.New(errs.CodeUsage, "unknown core subcommand %q", args[0]))
	}
}

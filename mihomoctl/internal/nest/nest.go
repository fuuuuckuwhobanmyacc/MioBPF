// Package nest parses flags interleaved with positional arguments, which the
// standard flag package does not support after the first positional.
package nest

import (
	"fmt"
	"strings"
)

type Args struct {
	Pos   []string
	flags map[string][]string
}

func Parse(args []string, boolFlags ...string) (*Args, error) {
	bools := make(map[string]bool, len(boolFlags))
	for _, b := range boolFlags {
		bools[b] = true
	}
	res := &Args{flags: map[string][]string{}}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			res.Pos = append(res.Pos, args[i+1:]...)
			break
		}
		if len(a) > 1 && strings.HasPrefix(a, "-") && a != "-" {
			name := strings.TrimLeft(a, "-")
			val := ""
			hasVal := false
			if idx := strings.Index(name, "="); idx >= 0 {
				val, hasVal = name[idx+1:], true
				name = name[:idx]
			}
			if bools[name] {
				if hasVal && (val == "false" || val == "0") {
					res.flags[name] = append(res.flags[name], "false")
				} else {
					res.flags[name] = append(res.flags[name], "true")
				}
				continue
			}
			if !hasVal {
				if i+1 >= len(args) {
					return nil, fmt.Errorf("flag --%s requires a value", name)
				}
				i++
				val = args[i]
			}
			res.flags[name] = append(res.flags[name], val)
			continue
		}
		res.Pos = append(res.Pos, a)
	}
	return res, nil
}

func (a *Args) Has(name string) bool {
	vals, ok := a.flags[name]
	if !ok || len(vals) == 0 {
		return false
	}
	return vals[len(vals)-1] != "false"
}

func (a *Args) Get(name, def string) string {
	vals, ok := a.flags[name]
	if !ok || len(vals) == 0 {
		return def
	}
	return vals[len(vals)-1]
}

// Lookup returns the flag value and whether the flag was present at all. It is
// used for tri-state options such as --auto-update=false versus not supplied.
func (a *Args) Lookup(name string) (string, bool) {
	vals, ok := a.flags[name]
	if !ok || len(vals) == 0 {
		return "", false
	}
	return vals[len(vals)-1], true
}

func (a *Args) All(name string) []string {
	return a.flags[name]
}

func (a *Args) Set(name, value string) {
	a.flags[name] = append(a.flags[name], value)
}

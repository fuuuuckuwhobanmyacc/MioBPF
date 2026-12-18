package rulesx

import (
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
)

type inboundBypassDoc struct {
	Listeners []inboundBypassListener `yaml:"listeners"`
}

type inboundBypassListener struct {
	BypassRuleSet []string `yaml:"bypass-rule-set"`
	Local         struct {
		BypassRuleSet []string `yaml:"bypass-rule-set"`
	} `yaml:"local"`
	Shared struct {
		BypassRuleSet []string `yaml:"bypass-rule-set"`
	} `yaml:"shared"`
}

// parseBypassRuleSets extracts rule-set names referenced by listeners[].bypass-rule-set.
// Scope-level bypass-rule-set fields (local/shared) are included because they are also
// enforced by the kernel bypass map and therefore need the same restart semantics.
func parseBypassRuleSets(data []byte) (map[string]bool, error) {
	var doc inboundBypassDoc
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, l := range doc.Listeners {
		for _, names := range [][]string{
			l.BypassRuleSet,
			l.Local.BypassRuleSet,
			l.Shared.BypassRuleSet,
		} {
			for _, n := range names {
				n = strings.TrimSpace(n)
				n = strings.TrimPrefix(n, "rule-set:")
				if n != "" {
					out[n] = true
				}
			}
		}
	}
	return out, nil
}

// loadBypassRuleSets reads the running runtime config first and the source inbound
// fragment as a fallback. The union is intentional: a stale config must never cause a
// rule set that is currently in the kernel bypass map to be hot-reloaded instead of
// restarting the core.
func loadBypassRuleSets(p paths.Paths) (map[string]bool, error) {
	files := []string{p.RuntimeConfig(), p.ConfigFragment("inbound.yaml")}
	out := map[string]bool{}
	read := 0
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, errs.Wrap(errs.CodeInternal, err, "read bypass-rule-set config %s", file)
		}
		sets, perr := parseBypassRuleSets(data)
		if perr != nil {
			return nil, errs.Wrap(errs.CodeCorrupt, perr, "parse bypass-rule-set config %s", file)
		}
		for name := range sets {
			out[name] = true
		}
		read++
	}
	if read == 0 {
		return nil, errs.New(errs.CodeNotFound, "no bypass-rule-set config found (runtime/config.yaml or config/inbound.yaml)")
	}
	return out, nil
}

// restartCore restarts the running core. Runtime-config rollback is intentionally not
// requested here: rule updater has its own .bak rollback and needs the first start
// failure to be visible so it can restore the old rule and start the core again.
func restartCore(p paths.Paths) error {
	if _, err := proc.Stop(p); err != nil {
		return err
	}
	_, err := proc.Start(p, proc.StartOptions{Timeout: 20 * time.Second})
	return err
}

package configx

import "strings"

// captivePortalProbeDomains are the well-known captive-portal probe hosts.
// Task #020 (v3 stage 2): the blanket low-AID exclusion is gone, so probes
// initiated from UIDs that are not excluded would be intercepted and matched
// by the normal rule chain. These DIRECT rules keep the probes on the direct
// path so the system's network validation stays accurate (a probe answered
// through the proxy chain would make the network look captive/broken).
var captivePortalProbeDomains = []string{
	"connectivitycheck.gstatic.com",
	"clients1.google.com",
	"clients2.google.com",
	"clients3.google.com",
	"detectportal.firefox.com",
}

// ntpDirectRule keeps NTP on the direct path for every UID (UDP/123).
const ntpDirectRule = "DST-PORT,123,DIRECT"

// infraRuleLines returns the infrastructure DIRECT rules that must be present
// in the merged config, in stable order.
func infraRuleLines() []string {
	lines := make([]string, 0, len(captivePortalProbeDomains)+1)
	for _, d := range captivePortalProbeDomains {
		lines = append(lines, "DOMAIN,"+d+",DIRECT")
	}
	lines = append(lines, ntpDirectRule)
	return lines
}

// injectInfraRules prepends the infrastructure DIRECT rules (captive-portal
// probes + NTP) to the merged config's rules list so they are evaluated before
// every other rule. Idempotent: a rule line that already exists anywhere in the
// list is not duplicated. Returns warnings when the rules list has an
// unexpected shape (the injection is then skipped, never guessed).
func injectInfraRules(merged map[string]any) []string {
	rules, present := merged["rules"]
	if !present {
		rules = []any{}
	}
	list, ok := rules.([]any)
	if !ok {
		return []string{"infrastructure rules: rules list has an unexpected shape; captive-portal/NTP DIRECT injection skipped"}
	}
	exists := make(map[string]bool, len(list))
	for _, item := range list {
		if s, ok := item.(string); ok {
			exists[strings.TrimSpace(s)] = true
		}
	}
	var prepend []string
	for _, line := range infraRuleLines() {
		if !exists[line] {
			prepend = append(prepend, line)
		}
	}
	if len(prepend) == 0 {
		return nil
	}
	out := make([]any, 0, len(prepend)+len(list))
	for _, line := range prepend {
		out = append(out, line)
	}
	out = append(out, list...)
	merged["rules"] = out
	return nil
}

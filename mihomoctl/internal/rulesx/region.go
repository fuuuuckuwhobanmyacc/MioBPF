package rulesx

import (
	"encoding/json"
	"os"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/regionx"
)

// DownloadRegion fetches and validates every rule-set of a region, returning the
// bytes keyed by provider name. Nothing is written to disk here; the caller
// applies them only after all downloads succeed (task #047 `rules region set`),
// so a partial region never lands on disk.
func DownloadRegion(p paths.Paths, code string) (map[string][]byte, error) {
	specs := regionx.Providers(code)
	out := make(map[string][]byte, len(specs))
	for _, s := range specs {
		buf, _, ferr := fetchRule(p, s.URL, "", true)
		if ferr != nil {
			return nil, errs.Wrap(errs.CodeFetch, ferr, "download region rule %s (%s)", s.Name, code)
		}
		out[s.Name] = buf
	}
	return out, nil
}

// WriteRegionRules atomically writes downloaded region rule-sets to disk.
func WriteRegionRules(p paths.Paths, data map[string][]byte) error {
	for name, buf := range data {
		if werr := fsx.AtomicWriteFile(p.RuleFile(name), buf, 0o600); werr != nil {
			return errs.Wrap(errs.CodeInternal, werr, "write rule file %s", name)
		}
	}
	return nil
}

// ActiveSources resolves the rule-sets the auto-updater should refresh: the
// selected region's providers (rules/region.json), or the default cn sources when
// no region is selected. sources.json entries override the catalog URLs for the
// same provider names. Auto-update is limited to the active region (confirmed
// plan), so a non-cn region never refreshes the unrelated cn defaults.
func ActiveSources(p paths.Paths) (map[string]Source, error) {
	region, err := regionx.LoadRegion(p)
	if err != nil {
		return nil, err
	}
	if region == "" || region == "cn" {
		return LoadSources(p)
	}
	out := map[string]Source{}
	for _, s := range regionx.Providers(region) {
		out[s.Name] = Source{URL: s.URL}
	}
	if data, rerr := os.ReadFile(p.RulesSources()); rerr == nil {
		var sf SourcesFile
		if json.Unmarshal(data, &sf) == nil {
			for n, s := range sf.Sources {
				if _, ok := out[n]; ok {
					out[n] = s
				}
			}
		}
	}
	return out, nil
}

// RescheduleAutoUpdate resets the auto-update schedule to the active region's
// cycle (ru=3h, others=24h) so a region switch takes effect immediately instead
// of inheriting the previous region's next_attempt.
func RescheduleAutoUpdate(p paths.Paths) error {
	region, err := regionx.LoadRegion(p)
	if err != nil {
		return err
	}
	st, exists, lerr := LoadAutoState(p)
	if lerr != nil || !exists {
		_, berr := EnsureAutoBaseline(p)
		return berr
	}
	st.NextAttempt = autoNow().Add(regionx.AutoUpdateInterval(region)).Unix()
	return SaveAutoState(p, st)
}
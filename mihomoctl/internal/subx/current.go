package subx

import (
	"sort"
	"strings"

	"mihomoctl/internal/nodesx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/redact"
)

// CurrentSelection is the subscription shown on the dashboard "当前订阅" card.
type CurrentSelection struct {
	Name          string    `json:"name"`
	ProfileTitle  string    `json:"profile_title,omitempty"`
	Enabled       bool      `json:"enabled"`
	Selection     string    `json:"selection"` // node | default_selected | only_enabled | first_enabled
	NodeHint      string    `json:"node_hint,omitempty"`
	NodeCount     int       `json:"node_count"`
	IntervalHours int       `json:"interval_hours,omitempty"`
	UpdatedAt     string    `json:"updated_at,omitempty"`
	LastStatus    string    `json:"last_status,omitempty"`
	LastError     string    `json:"last_error,omitempty"`
	UserInfo      *UserInfo `json:"userinfo,omitempty"`
	Used          int64     `json:"used"`
	Total         int64     `json:"total,omitempty"`
	Remaining     *int64    `json:"remaining,omitempty"`
	Expire        int64     `json:"expire,omitempty"`
}

// CurrentResult is the payload of `mihomoctl sub current`.
type CurrentResult struct {
	Current      *CurrentSelection `json:"current"`
	EnabledCount int               `json:"enabled_count"`
	EnabledNames []string          `json:"enabled_names"`
}

// Current picks the subscription currently backing traffic. Priority:
// 1) nodeHint (the live selected node) belongs to an enabled provider;
// 2) PROXY's default-selected node belongs to an enabled provider;
// 3) the sole enabled subscription;
// 4) the first enabled subscription (sorted by name).
func Current(p paths.Paths, nodeHint string) (*CurrentResult, error) {
	meta, err := LoadMeta(p)
	if err != nil {
		return nil, err
	}
	enabled := make([]string, 0, len(meta.Subscriptions))
	for name, sub := range meta.Subscriptions {
		if sub.Enabled {
			enabled = append(enabled, name)
		}
	}
	sort.Strings(enabled)
	out := &CurrentResult{EnabledCount: len(enabled), EnabledNames: enabled}
	if len(enabled) == 0 {
		return out, nil
	}
	enabledSet := map[string]bool{}
	for _, n := range enabled {
		enabledSet[n] = true
	}

	pick := func(reason, hint string) *CurrentSelection {
		name := ""
		sub := (*Sub)(nil)
		if hint != "" {
			if s, ok := meta.Subscriptions[hint]; ok && s.Enabled {
				name, sub = hint, s
			}
		}
		if sub == nil {
			return nil
		}
		sel := &CurrentSelection{
			Name:          name,
			ProfileTitle:  sub.ProfileTitle,
			Enabled:       sub.Enabled,
			Selection:     reason,
			NodeHint:      strings.TrimSpace(nodeHint),
			NodeCount:     sub.NodeCount,
			IntervalHours: sub.IntervalHours,
			UpdatedAt:     sub.UpdatedAt,
			LastStatus:    sub.LastStatus,
			LastError:     redact.String(sub.LastError),
			UserInfo:      sub.UserInfo,
		}
		if ui := sub.UserInfo; ui != nil {
			sel.Used = ui.Upload + ui.Download
			if sel.Used < 0 {
				sel.Used = 0
			}
			sel.Total = ui.Total
			sel.Expire = ui.Expire
			if ui.Total > 0 {
				rem := ui.Total - sel.Used
				if rem < 0 {
					rem = 0
				}
				sel.Remaining = &rem
			}
		}
		return sel
	}

	providerOf := func(node string) string {
		if node == "" {
			return ""
		}
		idx, ierr := nodesx.Load(p)
		if ierr != nil {
			return ""
		}
		if nd, ok := idx.Nodes[node]; ok && nd.Provider != "" && enabledSet[nd.Provider] {
			return nd.Provider
		}
		return ""
	}

	nodeHint = strings.TrimSpace(nodeHint)
	if prov := providerOf(nodeHint); prov != "" {
		out.Current = pick("node", prov)
		return out, nil
	}
	if idx, ierr := nodesx.Load(p); ierr == nil {
		if g := idx.Group("PROXY"); g != nil {
			if prov := providerOf(g.DefaultSelected); prov != "" {
				out.Current = pick("default_selected", prov)
				return out, nil
			}
		}
	}
	if len(enabled) == 1 {
		out.Current = pick("only_enabled", enabled[0])
		return out, nil
	}
	out.Current = pick("first_enabled", enabled[0])
	return out, nil
}

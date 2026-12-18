package subx

import (
	"sort"
	"strings"

	"mihomoctl/internal/configx"
	"mihomoctl/internal/nodesx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/redact"
)

// CurrentSelection is the subscription currently backing traffic, derived from
// PROXY's runtime/default selection and cache/nodes-index.json. There is no
// enabled flag anymore; every subscription is mounted all the time.
type CurrentSelection struct {
	Name         string    `json:"name"`
	ProfileTitle string    `json:"profile_title,omitempty"`
	Selection    string    `json:"selection"` // node | smart_group | default_selected
	NodeHint     string    `json:"node_hint,omitempty"`
	NodeCount    int       `json:"node_count"`
	UpdatedAt    string    `json:"last_updated,omitempty"`
	LastStatus   string    `json:"last_status,omitempty"`
	LastError    string    `json:"last_error,omitempty"`
	UpdateMode   string    `json:"update_mode,omitempty"`
	UserInfo     *UserInfo `json:"userinfo,omitempty"`
	Used         int64     `json:"used"`
	Total        int64     `json:"total,omitempty"`
	Remaining    *int64    `json:"remaining,omitempty"`
	Expire       int64     `json:"expire,omitempty"`
}

type CurrentResult struct {
	Current *CurrentSelection `json:"current"`
	Count   int               `json:"count"`
	Names   []string          `json:"names"`
}

func selectionFor(meta *Meta, name, reason, nodeHint string) *CurrentSelection {
	sub, ok := meta.Subscriptions[name]
	if !ok || sub == nil {
		return nil
	}
	sel := &CurrentSelection{
		Name: name, ProfileTitle: sub.ProfileTitle, Selection: reason, NodeHint: strings.TrimSpace(nodeHint),
		NodeCount: sub.NodeCount, UpdatedAt: sub.LastUpdated, LastStatus: sub.LastStatus,
		LastError: redact.String(sub.LastError), UpdateMode: sub.UpdateMode, UserInfo: sub.UserInfo,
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

// Current resolves the active subscription from a live PROXY selection hint
// (for example "Smart · name" or an effective prefixed node name), then from
// PROXY.default-selected in cache/nodes-index.json.
func Current(p paths.Paths, nodeHint string) (*CurrentResult, error) {
	meta, err := LoadMeta(p)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(meta.Subscriptions))
	for name := range meta.Subscriptions {
		names = append(names, name)
	}
	sort.Strings(names)
	out := &CurrentResult{Count: len(names), Names: names}
	if len(names) == 0 {
		return out, nil
	}
	idx, ierr := nodesx.Load(p)
	resolve := func(target string) (string, string) {
		target = strings.TrimSpace(target)
		if target == "" {
			return "", ""
		}
		if strings.HasPrefix(target, configx.SmartGroupPrefix) {
			name := strings.TrimPrefix(target, configx.SmartGroupPrefix)
			if _, ok := meta.Subscriptions[name]; ok {
				return name, "smart_group"
			}
		}
		if idx != nil {
			if nd, ok := idx.Nodes[target]; ok && nd.Provider != "" {
				if _, exists := meta.Subscriptions[nd.Provider]; exists {
					return nd.Provider, "node"
				}
			}
		}
		return "", ""
	}
	if ierr == nil {
		if name, reason := resolve(nodeHint); name != "" {
			out.Current = selectionFor(meta, name, reason, nodeHint)
			if out.Current != nil {
				return out, nil
			}
		}
		if g := idx.Group("PROXY"); g != nil {
			if name, _ := resolve(g.DefaultSelected); name != "" {
				out.Current = selectionFor(meta, name, "default_selected", nodeHint)
				if out.Current != nil {
					return out, nil
				}
			}
		}
	}
	// Keep a useful answer even if the cache is missing: infer from the name
	// of a Smart group hint only, otherwise report no active subscription.
	if name, reason := resolve(nodeHint); name != "" {
		out.Current = selectionFor(meta, name, reason, nodeHint)
	}
	return out, nil
}

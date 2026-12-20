// Package nodesx builds the rebuildable cache/nodes-index.json used by stopped
// core node browsing and preselection. Node names are the effective names seen
// by mihomo (including provider additional-prefix); display_name preserves the
// raw name for UI presentation.
package nodesx

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/store"
)

type Index struct {
	Schema        int             `json:"schema"`
	GeneratedAt   string          `json:"generated_at"`
	RuntimeSHA256 string          `json:"runtime_sha256,omitempty"`
	CoreVersion   string          `json:"core_version,omitempty"`
	Groups        []Group         `json:"groups"`
	Nodes         map[string]Node `json:"nodes"`
	Warnings      []string        `json:"warnings,omitempty"`
}

type Group struct {
	Name            string   `json:"name"`
	Type            string   `json:"type"`
	DefaultSelected string   `json:"default_selected,omitempty"`
	Hidden          bool     `json:"hidden,omitempty"`
	Members         []string `json:"members"`
}

type Node struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name,omitempty"`
	Type        string `json:"type"`
	Provider    string `json:"provider,omitempty"`
	Excluded    bool   `json:"excluded,omitempty"`
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

func str(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func strList(v any) []string {
	var out []string
	for _, it := range asList(v) {
		s := str(it)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func parseProxiesFile(path string) ([]Node, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	raw, ok := doc["proxies"]
	if !ok {
		return nil, fmt.Errorf("missing proxies")
	}
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, fmt.Errorf("proxies is empty")
	}
	var out []Node
	for _, it := range list {
		m := asMap(it)
		if m == nil {
			continue
		}
		name := str(m["name"])
		if name == "" {
			continue
		}
		out = append(out, Node{Name: name, Type: str(m["type"])})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no named proxies")
	}
	return out, nil
}

type nameFilter struct {
	include *regexp.Regexp
	exclude *regexp.Regexp
}

func compileNameFilter(include, exclude string) (*nameFilter, []string) {
	nf := &nameFilter{}
	warnings := []string{}
	if s := strings.TrimSpace(include); s != "" {
		re, err := regexp.Compile(s)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("invalid group filter %q: %v", s, err))
		} else {
			nf.include = re
		}
	}
	if s := strings.TrimSpace(exclude); s != "" {
		re, err := regexp.Compile(s)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("invalid group exclude-filter %q: %v", s, err))
		} else {
			nf.exclude = re
		}
	}
	return nf, warnings
}

func (f *nameFilter) allows(name string) bool {
	if f == nil {
		return true
	}
	if f.include != nil && !f.include.MatchString(name) {
		return false
	}
	if f.exclude != nil && f.exclude.MatchString(name) {
		return false
	}
	return true
}

// FromMerged extracts groups, inline proxies and file-provider nodes from the
// final merged runtime config. Provider node names include override prefix,
// and Excluded reflects the owning Smart group's native filters.
func FromMerged(merged map[string]any, p paths.Paths) *Index {
	idx := &Index{
		Schema:      2,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Nodes:       map[string]Node{},
		Groups:      []Group{},
	}
	providerNodes := map[string][]string{}

	// Inline proxies.
	for _, it := range asList(merged["proxies"]) {
		m := asMap(it)
		if m == nil {
			continue
		}
		name := str(m["name"])
		if name == "" {
			continue
		}
		if _, dup := idx.Nodes[name]; dup {
			idx.Warnings = append(idx.Warnings, "duplicate node name: "+name)
			continue
		}
		idx.Nodes[name] = Node{Name: name, Type: str(m["type"])}
	}

	// File providers. Every managed subscription is mounted by configx; keep
	// non-subscription hand-written file providers working as well.
	providers := asMap(merged["proxy-providers"])
	providerNames := make([]string, 0, len(providers))
	for name := range providers {
		providerNames = append(providerNames, name)
	}
	sort.Strings(providerNames)
	for _, name := range providerNames {
		pm := asMap(providers[name])
		typ := strings.ToLower(str(pm["type"]))
		if typ == "" && str(pm["path"]) != "" {
			typ = "file"
		}
		if typ != "file" {
			idx.Warnings = append(idx.Warnings, fmt.Sprintf("proxy-provider %q is type %q; remote providers are not indexed offline", name, typ))
			continue
		}
		providerPath := str(pm["path"])
		if providerPath == "" {
			idx.Warnings = append(idx.Warnings, fmt.Sprintf("proxy-provider %q has no path", name))
			continue
		}
		if !filepath.IsAbs(providerPath) {
			providerPath = filepath.Join(p.DataDir, providerPath)
		}
		rawNodes, err := parseProxiesFile(providerPath)
		if err != nil {
			idx.Warnings = append(idx.Warnings, fmt.Sprintf("proxy-provider %q file unusable (%v)", name, err))
			continue
		}
		prefix := ""
		if override := asMap(pm["override"]); override != nil {
			prefix = str(override["additional-prefix"])
		}
		for _, raw := range rawNodes {
			effective := prefix + raw.Name
			if _, exists := idx.Nodes[effective]; exists {
				idx.Warnings = append(idx.Warnings, fmt.Sprintf("duplicate node name %q from provider %q", effective, name))
				continue
			}
			nd := Node{Name: effective, Type: raw.Type, Provider: name}
			if prefix != "" && raw.Name != effective {
				nd.DisplayName = raw.Name
			}
			idx.Nodes[effective] = nd
			providerNodes[name] = append(providerNodes[name], effective)
		}
	}

	// Groups. PROXY gets every provider node through use. Each per-subscription
	// Smart group gets only nodes allowed by its native filter/exclude-filter,
	// and nodes excluded there are marked for the controller node list.
	for _, it := range asList(merged["proxy-groups"]) {
		g := asMap(it)
		if g == nil {
			continue
		}
		name := str(g["name"])
		if name == "" {
			continue
		}
		nf, fwarns := compileNameFilter(str(g["filter"]), str(g["exclude-filter"]))
		for _, w := range fwarns {
			idx.Warnings = append(idx.Warnings, fmt.Sprintf("group %s: %s", name, w))
		}
		grp := Group{
			Name:            name,
			Type:            str(g["type"]),
			DefaultSelected: str(g["default-selected"]),
			Hidden:          strings.EqualFold(str(g["hidden"]), "true"),
			Members:         []string{},
		}
		seen := map[string]bool{}
		for _, m := range strList(g["proxies"]) {
			if !seen[m] {
				seen[m] = true
				grp.Members = append(grp.Members, m)
			}
		}
		for _, prov := range strList(g["use"]) {
			for _, n := range providerNodes[prov] {
				if !nf.allows(n) {
					continue
				}
				if !seen[n] {
					seen[n] = true
					grp.Members = append(grp.Members, n)
				}
			}
		}
		idx.Groups = append(idx.Groups, grp)

		// The controller node list mirrors the owning Smart group's exclusions.
		if strings.HasPrefix(name, "Smart · ") {
			provider := strings.TrimPrefix(name, "Smart · ")
			if nodes, ok := providerNodes[provider]; ok {
				for _, n := range nodes {
					nd, exists := idx.Nodes[n]
					if !exists {
						continue
					}
					nd.Excluded = !nf.allows(n)
					idx.Nodes[n] = nd
				}
			}
		}
	}
	return idx
}

func Save(p paths.Paths, idx *Index) error {
	return store.WriteJSON(p.NodesIndex(), idx, 0o644)
}

func Load(p paths.Paths) (*Index, error) {
	idx := &Index{}
	if err := store.ReadJSON(p.NodesIndex(), idx); err != nil {
		if os.IsNotExist(err) {
			return nil, errs.New(errs.CodeNodesIndexMissing, "cache/nodes-index.json is missing; run `mihomoctl merge` or `mihomoctl sub update all` first")
		}
		return nil, errs.Wrap(errs.CodeCorrupt, err, "cache/nodes-index.json is corrupt; run `mihomoctl merge` to rebuild it")
	}
	if idx.Nodes == nil {
		idx.Nodes = map[string]Node{}
	}
	return idx, nil
}

func (idx *Index) Group(name string) *Group {
	for i := range idx.Groups {
		if idx.Groups[i].Name == name {
			return &idx.Groups[i]
		}
	}
	return nil
}

func (idx *Index) GroupHasMember(group, node string) bool {
	g := idx.Group(group)
	if g == nil {
		return false
	}
	for _, m := range g.Members {
		if m == node {
			return true
		}
	}
	return false
}

// SetRuntime anchors the index to a generated runtime config.
func (idx *Index) SetRuntime(hash, coreVersion string) {
	idx.RuntimeSHA256 = hash
	idx.CoreVersion = coreVersion
}

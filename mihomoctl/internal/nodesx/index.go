// Package nodesx builds the rebuildable cache/nodes-index.json used by stopped
// core node browsing and preselection.
package nodesx

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/store"
	"mihomoctl/internal/submeta"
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
	Name     string `json:"name"`
	Type     string `json:"type"`
	Provider string `json:"provider,omitempty"`
	Enabled  bool   `json:"enabled"`
}

type providerData struct {
	name  string
	nodes []Node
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

// FromMerged extracts groups, inline proxies and file-provider nodes.
func FromMerged(merged map[string]any, p paths.Paths) *Index {
	idx := &Index{
		Schema:      1,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Nodes:       map[string]Node{},
		Groups:      []Group{},
	}
	providerNodes := map[string][]string{}
	mergedProviders := map[string]bool{}

	metaState, metaPresent, metaErr := submeta.Load(p)
	if metaErr != nil {
		idx.Warnings = append(idx.Warnings, "subscriptions/meta.json unusable: "+metaErr.Error())
	}
	metaEnabled := map[string]bool{}
	if metaState != nil {
		for name, sub := range metaState.Subscriptions {
			metaEnabled[name] = sub.Enabled
		}
	}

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
		idx.Nodes[name] = Node{Name: name, Type: str(m["type"]), Enabled: true}
	}

	// File providers from the merged runtime config (enabled subscriptions plus
	// unmanaged custom providers).
	providers := asMap(merged["proxy-providers"])
	providerNames := make([]string, 0, len(providers))
	for name := range providers {
		providerNames = append(providerNames, name)
		mergedProviders[name] = true
	}
	sort.Strings(providerNames)
	for _, name := range providerNames {
		pm := asMap(providers[name])
		typ := strings.ToLower(str(pm["type"]))
		if typ == "" {
			if str(pm["path"]) != "" {
				typ = "file"
			}
		}
		if typ != "file" {
			idx.Warnings = append(idx.Warnings, fmt.Sprintf("proxy-provider %q is type %q; remote providers are not indexed offline", name, typ))
			continue
		}
		path := str(pm["path"])
		if path == "" {
			idx.Warnings = append(idx.Warnings, fmt.Sprintf("proxy-provider %q has no path", name))
			continue
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(p.DataDir, path)
		}
		nodes, err := parseProxiesFile(path)
		if err != nil {
			idx.Warnings = append(idx.Warnings, fmt.Sprintf("proxy-provider %q file unusable (%v)", name, err))
			continue
		}
		for _, nd := range nodes {
			providerNodes[name] = append(providerNodes[name], nd.Name)
			if _, exists := idx.Nodes[nd.Name]; exists {
				idx.Warnings = append(idx.Warnings, fmt.Sprintf("node name %q also appears in provider %q", nd.Name, name))
				continue
			}
			nd.Provider = name
			nd.Enabled = true
			if enabled, managed := metaEnabled[name]; managed {
				nd.Enabled = enabled
			}
			idx.Nodes[nd.Name] = nd
		}
	}

	// Groups. Membership comes from the merged runtime config, so nodes from
	// disabled subscriptions never appear as members of PROXY/SMART.
	for _, it := range asList(merged["proxy-groups"]) {
		g := asMap(it)
		if g == nil {
			continue
		}
		name := str(g["name"])
		if name == "" {
			continue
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
				if !seen[n] {
					seen[n] = true
					grp.Members = append(grp.Members, n)
				}
			}
		}
		idx.Groups = append(idx.Groups, grp)
	}

	// Keep local nodes of subscriptions that are not present in the runtime
	// (disabled subscriptions, or a missing provider definition) browsable while
	// the core is stopped. Their Enabled flag reflects meta.json.
	if metaPresent && metaState != nil {
		for _, name := range metaState.Names() {
			if mergedProviders[name] {
				continue
			}
			nodes, err := parseProxiesFile(p.ProviderFile(name))
			if err != nil {
				idx.Warnings = append(idx.Warnings, fmt.Sprintf("subscription %q provider file unusable (%v)", name, err))
				continue
			}
			for _, nd := range nodes {
				if _, exists := idx.Nodes[nd.Name]; exists {
					idx.Warnings = append(idx.Warnings, fmt.Sprintf("node name %q also appears in subscription %q", nd.Name, name))
					continue
				}
				nd.Provider = name
				nd.Enabled = metaState.Subscriptions[name].Enabled
				idx.Nodes[nd.Name] = nd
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
			return nil, errs.New(errs.CodeNotFound, "cache/nodes-index.json is missing; run `mihomoctl merge` or `mihomoctl sub update all` first")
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

// TouchGenerated keeps the generated timestamp stable for deterministic tests.
func (idx *Index) SetRuntime(hash, coreVersion string) {
	idx.RuntimeSHA256 = hash
	idx.CoreVersion = coreVersion
}

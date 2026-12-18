// Package subx implements local type:file subscription management. Subscriptions
// are fetched by mihomoctl (never by the core) into subscriptions/providers/.
package subx

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	"mihomoctl/internal/configx"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/httpc"
	"mihomoctl/internal/nodesx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/store"
	"mihomoctl/internal/txn"
	"mihomoctl/internal/yamlutil"
)

const DefaultUA = "clash.meta/1.19.0 mihomo/1.19.0"

type UserInfo struct {
	Upload   int64 `json:"upload"`
	Download int64 `json:"download"`
	Total    int64 `json:"total"`
	Expire   int64 `json:"expire"`
}

type Sub struct {
	Name          string            `json:"name"`
	ProfileTitle  string            `json:"profile_title,omitempty"`
	Source        string            `json:"source"`
	Kind          string            `json:"kind"` // remote | local
	IntervalHours int               `json:"interval_hours,omitempty"`
	Enabled       bool              `json:"enabled"`
	Headers       map[string]string `json:"headers,omitempty"`
	AddedAt       string            `json:"added_at"`
	UpdatedAt     string            `json:"updated_at,omitempty"`
	LastStatus    string            `json:"last_status,omitempty"`
	LastError     string            `json:"last_error,omitempty"`
	UserInfo      *UserInfo         `json:"userinfo,omitempty"`
	SHA256        string            `json:"sha256,omitempty"`
	NodeCount     int               `json:"node_count"`
}

type Meta struct {
	Schema        int             `json:"schema"`
	Subscriptions map[string]*Sub `json:"subscriptions"`
}

func LoadMeta(p paths.Paths) (*Meta, error) {
	m := &Meta{Schema: 1, Subscriptions: map[string]*Sub{}}
	data, err := os.ReadFile(p.SubMeta())
	if err != nil {
		if os.IsNotExist(err) {
			return m, nil
		}
		return nil, errs.Wrap(errs.CodeInternal, err, "read subscriptions/meta.json")
	}
	if err := json.Unmarshal(data, m); err != nil {
		return nil, errs.Wrap(errs.CodeCorrupt, err, "subscriptions/meta.json is corrupt")
	}
	if m.Subscriptions == nil {
		m.Subscriptions = map[string]*Sub{}
	}
	m.Schema = 1
	return m, nil
}

func SaveMeta(p paths.Paths, m *Meta) error {
	return store.WriteJSON(p.SubMeta(), m, 0o600)
}

var userInfoRe = regexp.MustCompile(`(?i)(upload|download|total|expire)\s*=\s*([0-9]+)`)

func ParseUserInfo(header string) *UserInfo {
	header = strings.TrimSpace(header)
	if header == "" {
		return nil
	}
	ui := &UserInfo{}
	found := false
	for _, m := range userInfoRe.FindAllStringSubmatch(header, -1) {
		val, err := strconv.ParseInt(m[2], 10, 64)
		if err != nil {
			continue
		}
		switch strings.ToLower(m[1]) {
		case "upload":
			ui.Upload = val
			found = true
		case "download":
			ui.Download = val
			found = true
		case "total":
			ui.Total = val
			found = true
		case "expire":
			ui.Expire = val
			found = true
		}
	}
	if !found {
		return nil
	}
	return ui
}

type fetched struct {
	data         []byte
	headers      string
	profileTitle string
	disposition  string
	kind         string
}

func isHTML(data []byte) bool {
	s := strings.TrimSpace(string(data))
	s = strings.TrimPrefix(s, "\ufeff")
	if s == "" {
		return false
	}
	low := strings.ToLower(s[:min(len(s), 512)])
	return strings.HasPrefix(low, "<") || strings.Contains(low, "<html")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// fetch downloads (or reads) a subscription into a temporary file, then loads
// it. Custom headers are sent in-process over HTTP; they never appear in any
// command line or temp headers file.
func fetch(p paths.Paths, src string, headers map[string]string) (*fetched, error) {
	src = strings.TrimSpace(src)
	if src == "" {
		return nil, errs.New(errs.CodeUsage, "empty source URL/path")
	}
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		if err := os.MkdirAll(p.RuntimeDir, 0o755); err != nil {
			return nil, err
		}
		tmp, err := os.CreateTemp(p.RuntimeDir, ".fetch-*.tmp")
		if err != nil {
			return nil, errs.Wrap(errs.CodeInternal, err, "create fetch temp file")
		}
		tmpPath := tmp.Name()
		_ = os.Chmod(tmpPath, 0o600)
		defer os.Remove(tmpPath)

		req, err := http.NewRequest(http.MethodGet, src, nil)
		if err != nil {
			_ = tmp.Close()
			return nil, errs.Wrap(errs.CodeUsage, err, "invalid subscription URL")
		}
		uaSet := false
		keys := make([]string, 0, len(headers))
		for k := range headers {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if strings.EqualFold(k, "user-agent") {
				uaSet = true
			}
			req.Header.Set(k, headers[k])
		}
		if !uaSet {
			req.Header.Set("User-Agent", DefaultUA)
		}
		client := httpc.Client(45 * time.Second)
		resp, err := client.Do(req)
		if err != nil {
			_ = tmp.Close()
			return nil, errs.Wrap(errs.CodeFetch, err, "download subscription")
		}
		defer resp.Body.Close()
		profileTitle := resp.Header.Get("Profile-Title")
		disposition := resp.Header.Get("Content-Disposition")
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_ = tmp.Close()
			return nil, errs.New(errs.CodeFetch, "subscription server returned HTTP %d", resp.StatusCode)
		}
		const maxSize = 40 << 20
		n, cerr := io.Copy(tmp, io.LimitReader(resp.Body, maxSize+1))
		if cerr != nil {
			_ = tmp.Close()
			return nil, errs.Wrap(errs.CodeFetch, cerr, "download subscription body")
		}
		if n > maxSize {
			_ = tmp.Close()
			return nil, errs.New(errs.CodeFetch, "subscription body exceeds %d bytes", maxSize)
		}
		if err := tmp.Close(); err != nil {
			return nil, errs.Wrap(errs.CodeInternal, err, "close fetch temp file")
		}
		data, err := os.ReadFile(tmpPath)
		if err != nil {
			return nil, errs.Wrap(errs.CodeFetch, err, "read downloaded subscription")
		}
		return &fetched{
			data:         data,
			headers:      resp.Header.Get("Subscription-Userinfo"),
			profileTitle: profileTitle,
			disposition:  disposition,
			kind:         "remote",
		}, nil
	}

	local := src
	if strings.HasPrefix(local, "file://") {
		local = strings.TrimPrefix(local, "file://")
	} else if strings.Contains(local, "://") {
		return nil, errs.New(errs.CodeUsage, "unsupported subscription scheme")
	}
	st, err := os.Stat(local)
	if err != nil || st.IsDir() {
		return nil, errs.New(errs.CodeNotFound, "local subscription file not found: %s", local)
	}
	if st.Size() > 40<<20 {
		return nil, errs.New(errs.CodeFetch, "local subscription file too large")
	}
	data, err := os.ReadFile(local)
	if err != nil {
		return nil, errs.Wrap(errs.CodeFetch, err, "read local subscription")
	}
	return &fetched{data: data, kind: "local"}, nil
}

type parsedSub struct {
	NodeCount int
	Names     []string
	Types     map[string]string
}

func validateSubscription(data []byte) (*parsedSub, error) {
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil, errs.New(errs.CodeValidate, "subscription file is empty")
	}
	if isHTML(data) {
		return nil, errs.New(errs.CodeValidate, "subscription response is HTML, not Clash/Mihomo YAML")
	}
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, errs.New(errs.CodeValidate, "subscription is not valid YAML: %v", err)
	}
	raw, ok := doc["proxies"]
	if !ok {
		return nil, errs.New(errs.CodeValidate, "subscription YAML has no `proxies` section")
	}
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, errs.New(errs.CodeValidate, "subscription `proxies` is empty")
	}
	seen := map[string]bool{}
	ps := &parsedSub{Types: map[string]string{}}
	for i, it := range list {
		m, ok := it.(map[string]any)
		if !ok {
			return nil, errs.New(errs.CodeValidate, "proxies[%d] is not a mapping", i)
		}
		name, _ := m["name"].(string)
		typ, _ := m["type"].(string)
		if strings.TrimSpace(name) == "" {
			return nil, errs.New(errs.CodeValidate, "proxies[%d] has no name", i)
		}
		if strings.TrimSpace(typ) == "" {
			return nil, errs.New(errs.CodeValidate, "proxy %q has no type", name)
		}
		if seen[name] {
			return nil, errs.New(errs.CodeValidate, "duplicate proxy name %q in subscription", name)
		}
		seen[name] = true
		ps.Names = append(ps.Names, name)
		ps.Types[name] = typ
	}
	ps.NodeCount = len(ps.Names)
	return ps, nil
}

// Redacted returns a copy safe for stdout/diagnostics.
func (s *Sub) Redacted() *Sub {
	c := *s
	if s.Kind == "remote" {
		c.Source = redact.URL(s.Source)
	}
	if len(s.Headers) > 0 {
		c.Headers = map[string]string{}
		for k := range s.Headers {
			c.Headers[k] = redact.Mask
		}
	}
	if c.LastError != "" {
		c.LastError = redact.String(c.LastError)
	}
	return &c
}

type AddOptions struct {
	IntervalHours int
	Headers       map[string]string
}

type UpdateResult struct {
	Name             string    `json:"name"`
	OK               bool      `json:"ok"`
	Error            string    `json:"error,omitempty"`
	Warnings         []string  `json:"warnings,omitempty"`
	NodeCount        int       `json:"node_count,omitempty"`
	UserInfo         *UserInfo `json:"userinfo,omitempty"`
	DefaultFallbacks []string  `json:"default_fallbacks,omitempty"`
	HotReloaded      bool      `json:"hot_reloaded,omitempty"`
	RolledBack       bool      `json:"rolled_back,omitempty"`
}

type OpResult struct {
	Name        string   `json:"name"`
	HotReloaded bool     `json:"hot_reloaded"`
	Restarted   bool     `json:"restarted,omitempty"`
	Warnings    []string `json:"warnings,omitempty"`
}

func withLock(p paths.Paths, fn func() error) error {
	if err := p.EnsureDataDirs(); err != nil {
		return errs.Wrap(errs.CodeInternal, err, "create data dirs")
	}
	lock, err := fsx.AcquireLock(p.LockFile())
	if err != nil {
		return errs.Wrap(errs.CodeInternal, err, "acquire CLI lock")
	}
	defer lock.Release()
	return fn()
}

func loadProxyGroups(p paths.Paths) (*yaml.Node, *yaml.Node, []byte, string, error) {
	path := p.ConfigFragment("proxy-groups.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, nil, "", errs.New(errs.CodeNotFound, "config/proxy-groups.yaml missing")
		}
		return nil, nil, nil, "", errs.Wrap(errs.CodeInternal, err, "read proxy-groups.yaml")
	}
	doc, err := yamlutil.Parse(data)
	if err != nil {
		return nil, nil, nil, "", errs.Wrap(errs.CodeCorrupt, err, "config/proxy-groups.yaml is corrupt")
	}
	root, err := yamlutil.Root(doc)
	if err != nil {
		return nil, nil, nil, "", errs.Wrap(errs.CodeCorrupt, err, "config/proxy-groups.yaml is corrupt")
	}
	return doc, root, data, fsx.SHA256Bytes(data), nil
}

func checkRevision(p paths.Paths, name, hash string, force bool) error {
	if force {
		return nil
	}
	revs, err := store.LoadRevisions(p.RevisionsFile())
	if err != nil {
		return err
	}
	return revs.Check(name, hash)
}

func saveProxyGroupsNode(p paths.Paths, doc *yaml.Node) ([]byte, error) {
	out, err := yamlutil.Marshal(doc)
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternal, err, "marshal proxy-groups.yaml")
	}
	if err := fsx.AtomicWriteFile(p.ConfigFragment("proxy-groups.yaml"), out, 0o600); err != nil {
		return nil, errs.Wrap(errs.CodeInternal, err, "write proxy-groups.yaml")
	}
	return out, nil
}

func providerSpec(name, path string) *yaml.Node {
	m := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	yamlutil.MapSet(m, "type", yamlutil.StrNode("file"))
	yamlutil.MapSet(m, "path", yamlutil.StrNode(path))
	return m
}

func patchProviderAdd(root *yaml.Node, name, providerPath string) {
	prov := yamlutil.MapEnsure(root, "proxy-providers")
	existing := yamlutil.MapGet(prov, name)
	if existing != nil && existing.Kind == yaml.MappingNode {
		yamlutil.MapSet(existing, "type", yamlutil.StrNode("file"))
		yamlutil.MapSet(existing, "path", yamlutil.StrNode(providerPath))
		return
	}
	yamlutil.MapSet(prov, name, providerSpec(name, providerPath))
}

func patchProviderRemove(root *yaml.Node, name string) {
	prov := yamlutil.MapGet(root, "proxy-providers")
	if prov != nil && prov.Kind == yaml.MappingNode {
		yamlutil.MapDelete(prov, name)
	}
}

func shouldEnableNewSubscription(meta *Meta) bool {
	return len(meta.Subscriptions) == 0
}

func ensureSoleSubscriptionEnabled(meta *Meta) bool {
	if len(meta.Subscriptions) != 1 {
		return false
	}
	for _, sub := range meta.Subscriptions {
		if sub != nil && !sub.Enabled {
			sub.Enabled = true
			return true
		}
	}
	return false
}

// Add fetches, validates, and installs a new subscription atomically. The first
// subscription is enabled by default; later subscriptions start disabled.
// An empty name uses the airport-provided title (Profile-Title -> filename ->
// host -> "订阅"), matching NetProxy's naming rules.
func Add(p paths.Paths, name, src string, opts AddOptions) (*Sub, *configx.BuildResult, *OpResult, error) {
	name = strings.TrimSpace(name)
	autoNamed := name == ""
	if !autoNamed {
		if err := validateName(name); err != nil {
			return nil, nil, nil, err
		}
	}
	var sub *Sub
	var build *configx.BuildResult
	var op *OpResult
	err := withLock(p, func() error {
		meta, err := LoadMeta(p)
		if err != nil {
			return err
		}
		if !autoNamed {
			if _, exists := meta.Subscriptions[name]; exists {
				return errs.New("already_exists", "subscription %q already exists", name)
			}
		}
		doc, root, _, hash, err := loadProxyGroups(p)
		if err != nil {
			return err
		}
		if err := checkRevision(p, "proxy-groups.yaml", hash, false); err != nil {
			return err
		}
		f, err := fetch(p, src, opts.Headers)
		if err != nil {
			return err
		}
		ps, err := validateSubscription(f.data)
		if err != nil {
			return err
		}
		if autoNamed {
			name = uniqueAutoName(meta, autoName(f, src))
			if err := validateName(name); err != nil {
				return err
			}
		}
		title := decodeProfileTitle(f.profileTitle)
		snap := txn.Capture(p.SubMeta(), p.ProviderFile(name), p.ConfigFragment("proxy-groups.yaml"),
			p.RuntimeConfig(), p.RuntimeConfigBak(), p.NodesIndex(), p.RevisionsFile())
		now := time.Now().UTC().Format(time.RFC3339)
		sub = &Sub{
			Name: name, ProfileTitle: title, Source: src, Kind: f.kind, IntervalHours: opts.IntervalHours,
			Enabled: shouldEnableNewSubscription(meta), Headers: opts.Headers, AddedAt: now, UpdatedAt: now,
			LastStatus: "ok", SHA256: fsx.SHA256Bytes(f.data), NodeCount: ps.NodeCount,
			UserInfo: ParseUserInfo(f.headers),
		}
		if err := fsx.AtomicWriteFile(p.ProviderFile(name), f.data, 0o600); err != nil {
			snap.Restore()
			return errs.Wrap(errs.CodeInternal, err, "write provider file")
		}
		meta.Subscriptions[name] = sub
		if err := SaveMeta(p, meta); err != nil {
			snap.Restore()
			return err
		}
		ensureSubscriptionProviders(root, p, meta)
		warnings := syncManagedGroupUse(root, sortedEnabledNames(meta))
		if _, err := saveProxyGroupsNode(p, doc); err != nil {
			snap.Restore()
			return err
		}
		b, err := configx.Build(p)
		if err != nil {
			snap.Restore()
			return err
		}
		fallbacks, patched := applySelectFallbacks(b.Merged, p, root)
		warnings = append(warnings, fallbacks...)
		if patched {
			if _, err := saveProxyGroupsNode(p, doc); err != nil {
				snap.Restore()
				return err
			}
			if b, err = configx.BuildFast(p); err != nil {
				snap.Restore()
				return err
			}
		}
		if err := configx.Commit(p, b); err != nil {
			snap.Restore()
			return err
		}
		op = &OpResult{Name: name, Warnings: warnings}
		if running, _ := proc.IsRunning(p); running {
			if rerr := reloadConfig(p); rerr != nil {
				op.Warnings = append(op.Warnings, "on-disk config updated, but hot reload failed: "+redact.String(rerr.Error()))
			} else {
				op.HotReloaded = true
			}
		}
		build = b
		return nil
	})
	if err != nil {
		return nil, nil, nil, err
	}
	return sub.Redacted(), build, op, nil
}

// Remove deletes a subscription from config and disk.
func Remove(p paths.Paths, name string) (*OpResult, error) {
	if err := validateName(name); err != nil {
		return nil, err
	}
	var op *OpResult
	err := withLock(p, func() error {
		meta, err := LoadMeta(p)
		if err != nil {
			return err
		}
		if _, exists := meta.Subscriptions[name]; !exists {
			return errs.New(errs.CodeNotFound, "subscription %q not found", name)
		}
		doc, root, _, hash, err := loadProxyGroups(p)
		if err != nil {
			return err
		}
		if err := checkRevision(p, "proxy-groups.yaml", hash, false); err != nil {
			return err
		}
		snap := txn.Capture(p.SubMeta(), p.ProviderFile(name), p.ConfigFragment("proxy-groups.yaml"),
			p.RuntimeConfig(), p.RuntimeConfigBak(), p.NodesIndex(), p.RevisionsFile())
		delete(meta.Subscriptions, name)
		ensureSoleSubscriptionEnabled(meta)
		patchProviderRemove(root, name)
		ensureSubscriptionProviders(root, p, meta)
		warnings := syncManagedGroupUse(root, sortedEnabledNames(meta))
		if _, err := saveProxyGroupsNode(p, doc); err != nil {
			snap.Restore()
			return err
		}
		if err := SaveMeta(p, meta); err != nil {
			snap.Restore()
			return err
		}
		_ = os.Remove(p.ProviderFile(name))
		b, err := configx.Build(p)
		if err != nil {
			snap.Restore()
			return err
		}
		fallbacks, patched := applySelectFallbacks(b.Merged, p, root)
		warnings = append(warnings, fallbacks...)
		if patched {
			if _, err := saveProxyGroupsNode(p, doc); err != nil {
				snap.Restore()
				return err
			}
			if b, err = configx.BuildFast(p); err != nil {
				snap.Restore()
				return err
			}
		}
		if err := configx.Commit(p, b); err != nil {
			snap.Restore()
			return err
		}
		op = &OpResult{Name: name, Warnings: warnings}
		if running, _ := proc.IsRunning(p); running {
			if rerr := reloadConfig(p); rerr != nil {
				op.Warnings = append(op.Warnings, "on-disk config updated, but hot reload failed: "+redact.String(rerr.Error()))
			} else {
				op.HotReloaded = true
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return op, nil
}

// Use makes name the only enabled subscription. Provider files and node
// selections are preserved; only enabled flags and managed group use lists change.
func Use(p paths.Paths, name string) (*OpResult, error) {
	return applyActiveSubsWithOps(p, name, defaultActiveSubsOps)
}

type activeSubsOps struct {
	running   func(paths.Paths) (bool, int)
	stop      func(paths.Paths) (*proc.StopResult, error)
	start     func(paths.Paths, proc.StartOptions) (*proc.StartResult, error)
	build     func(paths.Paths) (*configx.BuildResult, error)
	buildFast func(paths.Paths) (*configx.BuildResult, error)
	commit    func(paths.Paths, *configx.BuildResult) error
}

var defaultActiveSubsOps = activeSubsOps{
	running:   proc.IsRunning,
	stop:      proc.Stop,
	start:     proc.Start,
	build:     configx.Build,
	buildFast: configx.BuildFast,
	commit:    configx.Commit,
}

func planActiveSubs(meta *Meta, name string) (map[string]bool, bool, error) {
	if sub, exists := meta.Subscriptions[name]; !exists || sub == nil {
		return nil, false, errs.New(errs.CodeNotFound, "subscription %q not found", name)
	}
	desired := make(map[string]bool, len(meta.Subscriptions))
	changed := false
	for n, s := range meta.Subscriptions {
		was := s != nil && s.Enabled
		want := n == name
		desired[n] = want
		if want != was {
			changed = true
		}
	}
	return desired, changed, nil
}

func applyActiveSubsWithOps(p paths.Paths, name string, ops activeSubsOps) (*OpResult, error) {
	if err := validateName(name); err != nil {
		return nil, err
	}
	var op *OpResult
	err := withLock(p, func() error {
		meta, err := LoadMeta(p)
		if err != nil {
			return err
		}
		desired, changed, err := planActiveSubs(meta, name)
		if err != nil {
			return err
		}
		if !changed {
			op = &OpResult{Name: name}
			return nil
		}
		if desired[name] && !meta.Subscriptions[name].Enabled && !fsx.Exists(p.ProviderFile(name)) {
			return errs.New(errs.CodeNotFound, "provider file for %q is missing; run `mihomoctl sub update %s` after re-adding", name, name)
		}
		doc, root, _, hash, err := loadProxyGroups(p)
		if err != nil {
			return err
		}
		if err := checkRevision(p, "proxy-groups.yaml", hash, false); err != nil {
			return err
		}
		snap := txn.Capture(p.SubMeta(), p.ConfigFragment("proxy-groups.yaml"),
			p.RuntimeConfig(), p.RuntimeConfigBak(), p.NodesIndex(), p.RevisionsFile())

		for n, want := range desired {
			if s := meta.Subscriptions[n]; s != nil {
				s.Enabled = want
			}
		}
		if err := SaveMeta(p, meta); err != nil {
			snap.Restore()
			return err
		}
		ensureSubscriptionProviders(root, p, meta)
		warnings := syncManagedGroupUse(root, sortedEnabledNames(meta))
		if _, err := saveProxyGroupsNode(p, doc); err != nil {
			snap.Restore()
			return err
		}
		b, err := ops.build(p)
		if err != nil {
			snap.Restore()
			return err
		}
		fallbacks, patched := applySelectFallbacks(b.Merged, p, root)
		warnings = append(warnings, fallbacks...)
		if patched {
			if _, err := saveProxyGroupsNode(p, doc); err != nil {
				snap.Restore()
				return err
			}
			if b, err = ops.buildFast(p); err != nil {
				snap.Restore()
				return err
			}
		}
		if err := ops.commit(p, b); err != nil {
			snap.Restore()
			return err
		}
		restarted := false
		if running, _ := ops.running(p); running {
			stopRes, serr := ops.stop(p)
			if serr != nil {
				snap.Restore()
				return errs.Wrap("core_restart_failed", serr, "restart core after subscription change")
			}
			if stopRes == nil || !stopRes.AlreadyStopped {
				if _, startErr := ops.start(p, proc.StartOptions{Timeout: 20 * time.Second, SkipMerge: true}); startErr != nil {
					snap.Restore()
					if _, recoveryErr := ops.start(p, proc.StartOptions{Timeout: 20 * time.Second, SkipMerge: true}); recoveryErr != nil {
						msg := "core restart failed; changes rolled back; restoring old core also failed: " + redact.String(recoveryErr.Error())
						return errs.Wrap("core_restart_failed", startErr, "%s", msg)
					}
					return errs.Wrap("core_restart_failed", startErr, "core restart failed; changes rolled back and old core restarted")
				}
				restarted = true
			}
		}
		op = &OpResult{Name: name, Restarted: restarted, Warnings: warnings}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if op == nil {
		op = &OpResult{Name: name}
	}
	return op, nil
}

// ensureSubscriptionProviders keeps every managed subscription defined in the
// source proxy-providers map. merge-time filtering decides which definitions
// actually reach runtime/config.yaml.
func ensureSubscriptionProviders(root *yaml.Node, p paths.Paths, meta *Meta) {
	names := make([]string, 0, len(meta.Subscriptions))
	for name := range meta.Subscriptions {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		patchProviderAdd(root, name, p.ProviderFile(name))
	}
}

func sortedEnabledNames(meta *Meta) []string {
	names := make([]string, 0, len(meta.Subscriptions))
	for name, sub := range meta.Subscriptions {
		if sub != nil && sub.Enabled {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// syncManagedGroupUse writes the explicit enabled-subscription use lists into
// PROXY and SMART and removes fields that would pull in every provider again.
func syncManagedGroupUse(root *yaml.Node, enabled []string) []string {
	warnings := []string{}
	for _, groupName := range []string{"PROXY", "SMART"} {
		group := yamlutil.FindGroup(root, groupName)
		if group == nil {
			warnings = append(warnings, fmt.Sprintf("group %q not found; update its `use` list manually", groupName))
			continue
		}
		yamlutil.MapDelete(group, "include-all")
		yamlutil.MapDelete(group, "include-all-providers")
		current := yamlutil.SeqToStr(yamlutil.MapGet(group, "use"))
		if !sameStringList(current, enabled) {
			yamlutil.MapSet(group, "use", yamlutil.StrSeq(enabled))
		}
		if groupName == "SMART" {
			proxies := yamlutil.MapGet(group, "proxies")
			placed := yamlutil.SeqToStr(proxies)
			if len(enabled) > 0 {
				if len(placed) == 1 && (placed[0] == "REJECT" || placed[0] == "DIRECT") {
					proxies.Content = nil
				}
			} else if len(placed) == 0 {
				yamlutil.MapSet(group, "proxies", yamlutil.StrSeq([]string{"REJECT"}))
			}
		}
	}
	return warnings
}

func sameStringList(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func reloadConfig(p paths.Paths) error {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	return proc.Client(p).ReloadConfig(ctx, p.RuntimeConfig(), false)
}

func reloadProvider(p paths.Paths, name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return proc.Client(p).UpdateProxyProvider(ctx, name)
}

func recordFailure(p paths.Paths, name string, cause error) {
	meta, err := LoadMeta(p)
	if err != nil {
		return
	}
	if sub, ok := meta.Subscriptions[name]; ok {
		sub.LastStatus = "error"
		sub.LastError = redact.String(cause.Error())
		_ = SaveMeta(p, meta)
	}
}

// applySelectFallbacks checks every type:select group's default-selected
// against the rebuilt member list and falls back to the group's first member.
func applySelectFallbacks(merged map[string]any, p paths.Paths, root *yaml.Node) (warnings []string, patched bool) {
	idx := nodesx.FromMerged(merged, p)
	for _, g := range idx.Groups {
		if g.Type != "select" || g.DefaultSelected == "" {
			continue
		}
		valid := false
		for _, m := range g.Members {
			if m == g.DefaultSelected {
				valid = true
				break
			}
		}
		if valid || len(g.Members) == 0 {
			continue
		}
		fallback := g.Members[0]
		node := yamlutil.FindGroup(root, g.Name)
		if node == nil {
			continue
		}
		yamlutil.MapSet(node, "default-selected", yamlutil.StrNode(fallback))
		patched = true
		warnings = append(warnings, fmt.Sprintf("group %s: default-selected %q no longer exists; fell back to %q", g.Name, g.DefaultSelected, fallback))
	}
	return warnings, patched
}

// UpdateOne refreshes one subscription transactionally. On any failure the old
// provider file, config fragments, runtime config, index, and metadata survive.
func UpdateOne(p paths.Paths, name string) (*UpdateResult, error) {
	if err := validateName(name); err != nil {
		return nil, err
	}
	var res *UpdateResult
	err := withLock(p, func() error {
		var uerr error
		res, uerr = updateOneLocked(p, name)
		return uerr
	})
	if err != nil {
		if res == nil {
			res = &UpdateResult{Name: name, OK: false, Error: redact.String(err.Error())}
		}
		return res, err
	}
	return res, nil
}

func updateOneLocked(p paths.Paths, name string) (*UpdateResult, error) {
	res := &UpdateResult{Name: name}
	meta, err := LoadMeta(p)
	if err != nil {
		return res, err
	}
	sub, exists := meta.Subscriptions[name]
	if !exists {
		return res, errs.New(errs.CodeNotFound, "subscription %q not found", name)
	}
	doc, root, _, hash, err := loadProxyGroups(p)
	if err != nil {
		return res, err
	}
	if err := checkRevision(p, "proxy-groups.yaml", hash, false); err != nil {
		res.Error = err.Error()
		return res, err
	}
	f, ferr := fetch(p, sub.Source, sub.Headers)
	if ferr != nil {
		recordFailure(p, name, ferr)
		res.Error = redact.String(ferr.Error())
		return res, ferr
	}
	ps, verr := validateSubscription(f.data)
	if verr != nil {
		recordFailure(p, name, verr)
		res.Error = redact.String(verr.Error())
		return res, verr
	}
	snap := txn.Capture(p.SubMeta(), p.ProviderFile(name), p.ConfigFragment("proxy-groups.yaml"),
		p.RuntimeConfig(), p.RuntimeConfigBak(), p.NodesIndex(), p.RevisionsFile())
	rollback := func(cause error) error {
		if rerr := snap.Restore(); rerr != nil {
			res.Warnings = append(res.Warnings, "rollback restore issue: "+rerr.Error())
		}
		recordFailure(p, name, cause)
		res.RolledBack = true
		res.OK = false
		res.Error = redact.String(cause.Error())
		return cause
	}
	if err := fsx.AtomicWriteFile(p.ProviderFile(name), f.data, 0o600); err != nil {
		return res, rollback(err)
	}
	b, err := configx.Build(p)
	if err != nil {
		return res, rollback(err)
	}
	// Verify default-selected still exists; fall back to the group's first member.
	if fallbacks, patched := applySelectFallbacks(b.Merged, p, root); patched {
		res.Warnings = append(res.Warnings, fallbacks...)
		res.DefaultFallbacks = append(res.DefaultFallbacks, fallbacks...)
		if _, err := saveProxyGroupsNode(p, doc); err != nil {
			return res, rollback(err)
		}
		if b, err = configx.BuildFast(p); err != nil {
			return res, rollback(err)
		}
	}
	if err := configx.Commit(p, b); err != nil {
		return res, rollback(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	sub.UpdatedAt = now
	sub.LastStatus = "ok"
	sub.LastError = ""
	sub.SHA256 = fsx.SHA256Bytes(f.data)
	sub.NodeCount = ps.NodeCount
	if ui := ParseUserInfo(f.headers); ui != nil {
		sub.UserInfo = ui
	}
	if title := decodeProfileTitle(f.profileTitle); title != "" {
		sub.ProfileTitle = title
	}
	if err := SaveMeta(p, meta); err != nil {
		return res, rollback(err)
	}
	res.OK = true
	res.NodeCount = ps.NodeCount
	res.UserInfo = sub.UserInfo
	if sub.Enabled {
		if running, _ := proc.IsRunning(p); running {
			if err := reloadProvider(p, name); err != nil {
				// Spec: keep old files and old index when hot reload fails.
				return res, rollback(err)
			}
			res.HotReloaded = true
		}
	}
	return res, nil
}

// UpdateAll refreshes every enabled subscription; failures are isolated per item.
func UpdateAll(p paths.Paths) ([]*UpdateResult, error) {
	meta, err := LoadMeta(p)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(meta.Subscriptions))
	for n, s := range meta.Subscriptions {
		if s.Enabled {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	results := []*UpdateResult{}
	for _, n := range names {
		res, _ := UpdateOne(p, n)
		if res == nil {
			res = &UpdateResult{Name: n, OK: false}
		}
		results = append(results, res)
	}
	return results, nil
}

// List returns subscriptions sorted by name, redacted.
func List(p paths.Paths) ([]*Sub, error) {
	meta, err := LoadMeta(p)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(meta.Subscriptions))
	for n := range meta.Subscriptions {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]*Sub, 0, len(names))
	for _, n := range names {
		out = append(out, meta.Subscriptions[n].Redacted())
	}
	return out, nil
}

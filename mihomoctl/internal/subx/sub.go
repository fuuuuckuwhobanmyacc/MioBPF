// Package subx implements local type:file subscription management. Subscriptions
// are fetched by mihomoctl (never by the core) into subscriptions/providers/.
package subx

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/store"
)

const (
	DefaultUA = "clash.meta/1.19.0 mihomo/1.19.0"

	MetaSchema = 2

	UpdateModeAuto   = "auto"
	UpdateModeDirect = "direct"
	UpdateModeProxy  = "proxy"

	SourceRemote = "remote"
	SourceLocal  = "local"

	MinUpdateIntervalHours     = 1
	MaxUpdateIntervalHours     = 720
	DefaultUpdateIntervalHours = 24
)

type UserInfo struct {
	Upload   int64 `json:"upload"`
	Download int64 `json:"download"`
	Total    int64 `json:"total"`
	Expire   int64 `json:"expire"`
}

// Sub is the schema-2 persisted subscription record. Completed updates only
// update last_* fields; there is intentionally no update-history array.
type Sub struct {
	Name                string            `json:"name"`
	ProfileTitle        string            `json:"profile_title,omitempty"`
	SourceType          string            `json:"source_type"`
	URL                 string            `json:"url"`
	UpdateMode          string            `json:"update_mode"`
	LastUpdateMode      string            `json:"last_update_mode"`
	AutoUpdate          bool              `json:"auto_update"`
	UpdateIntervalHours int               `json:"update_interval_hours"`
	Filter              string            `json:"filter"`
	ExcludeFilter       string            `json:"exclude_filter"`
	HeadersFile         string            `json:"headers_file"`
	AddedAt             string            `json:"added_at"`
	LastUpdated         string            `json:"last_updated"`
	LastStatus          string            `json:"last_status"`
	LastError           string            `json:"last_error"`
	UserInfo            *UserInfo         `json:"userinfo"`
	SHA256              string            `json:"sha256,omitempty"`
	NodeCount           int               `json:"node_count"`
	Headers             map[string]string `json:"-"`
}

type Meta struct {
	Schema        int             `json:"schema"`
	Subscriptions map[string]*Sub `json:"subscriptions"`
}

// diskSub accepts both the old (schema 1) and new field names. SaveMeta never
// writes these legacy fields back.
type diskSub struct {
	Name                string            `json:"name"`
	ProfileTitle        string            `json:"profile_title,omitempty"`
	SourceType          string            `json:"source_type,omitempty"`
	URL                 string            `json:"url,omitempty"`
	Source              string            `json:"source,omitempty"`
	Kind                string            `json:"kind,omitempty"`
	Enabled             *bool             `json:"enabled,omitempty"`
	UpdateMode          string            `json:"update_mode,omitempty"`
	LastUpdateMode      string            `json:"last_update_mode,omitempty"`
	AutoUpdate          *bool             `json:"auto_update,omitempty"`
	UpdateIntervalHours int               `json:"update_interval_hours,omitempty"`
	IntervalHours       int               `json:"interval_hours,omitempty"`
	Filter              string            `json:"filter,omitempty"`
	ExcludeFilter       string            `json:"exclude_filter,omitempty"`
	HeadersFile         string            `json:"headers_file,omitempty"`
	Headers             map[string]string `json:"headers,omitempty"`
	AddedAt             string            `json:"added_at,omitempty"`
	UpdatedAt           string            `json:"updated_at,omitempty"`
	LastUpdated         string            `json:"last_updated,omitempty"`
	LastStatus          string            `json:"last_status,omitempty"`
	LastError           string            `json:"last_error,omitempty"`
	UserInfo            *UserInfo         `json:"userinfo,omitempty"`
	SHA256              string            `json:"sha256,omitempty"`
	NodeCount           int               `json:"node_count,omitempty"`
}

func NormalizeUpdateMode(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", UpdateModeAuto:
		return UpdateModeAuto, nil
	case UpdateModeDirect:
		return UpdateModeDirect, nil
	case UpdateModeProxy:
		return UpdateModeProxy, nil
	default:
		return "", errs.New(errs.CodeUsage, "update_mode must be one of auto, direct, proxy")
	}
}

func ValidateUpdateIntervalHours(n int) error {
	if n < MinUpdateIntervalHours || n > MaxUpdateIntervalHours {
		return errs.New(errs.CodeUsage, "update_interval_hours must be in %d..%d", MinUpdateIntervalHours, MaxUpdateIntervalHours)
	}
	return nil
}

func validateFilter(field, pattern string) error {
	if strings.TrimSpace(pattern) == "" {
		return nil
	}
	if _, err := regexp.Compile(pattern); err != nil {
		return errs.New(errs.CodeUsage, "%s is not a valid regular expression: %v", field, err)
	}
	return nil
}

func inferSourceType(src string) string {
	low := strings.ToLower(strings.TrimSpace(src))
	if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") {
		return SourceRemote
	}
	return SourceLocal
}

func normalizeSourceType(v string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", SourceRemote:
		return SourceRemote, nil
	case SourceLocal:
		return SourceLocal, nil
	default:
		return "", errs.New(errs.CodeUsage, "source_type must be remote or local")
	}
}

func normalizeDiskSub(p paths.Paths, name string, d diskSub) (*Sub, error) {
	s := &Sub{
		Name:                name,
		ProfileTitle:        d.ProfileTitle,
		SourceType:          d.SourceType,
		URL:                 d.URL,
		UpdateMode:          d.UpdateMode,
		LastUpdateMode:      d.LastUpdateMode,
		UpdateIntervalHours: d.UpdateIntervalHours,
		Filter:              d.Filter,
		ExcludeFilter:       d.ExcludeFilter,
		HeadersFile:         d.HeadersFile,
		AddedAt:             d.AddedAt,
		LastUpdated:         d.LastUpdated,
		LastStatus:          d.LastStatus,
		LastError:           d.LastError,
		UserInfo:            d.UserInfo,
		SHA256:              d.SHA256,
		NodeCount:           d.NodeCount,
	}
	if s.SourceType == "" {
		if d.Kind != "" {
			s.SourceType = d.Kind
		} else if d.Source != "" {
			s.SourceType = inferSourceType(d.Source)
		} else {
			s.SourceType = inferSourceType(s.URL)
		}
	}
	if s.URL == "" {
		s.URL = d.Source
	}
	if s.LastUpdated == "" {
		s.LastUpdated = d.UpdatedAt
	}
	mode, err := NormalizeUpdateMode(s.UpdateMode)
	if err != nil {
		return nil, fmt.Errorf("subscription %q: %w", name, err)
	}
	s.UpdateMode = mode
	// Old interval_hours=0 meant automatic updates disabled; >0 enabled them.
	if d.AutoUpdate != nil {
		s.AutoUpdate = *d.AutoUpdate
	} else {
		s.AutoUpdate = d.IntervalHours > 0 && d.UpdateIntervalHours == 0
	}
	if s.UpdateIntervalHours == 0 {
		if d.IntervalHours > 0 {
			s.UpdateIntervalHours = d.IntervalHours
		} else {
			s.UpdateIntervalHours = DefaultUpdateIntervalHours
		}
	}
	if s.UpdateIntervalHours < MinUpdateIntervalHours || s.UpdateIntervalHours > MaxUpdateIntervalHours {
		return nil, fmt.Errorf("subscription %q: update_interval_hours out of range: %d", name, s.UpdateIntervalHours)
	}
	// Legacy schema kept custom headers inline in meta.json. Move them to a
	// dedicated 0600 file, never into a command line or a diagnostic bundle.
	if s.HeadersFile == "" && len(d.Headers) > 0 {
		path, werr := writeHeadersFile(p, name, d.Headers)
		if werr != nil {
			return nil, werr
		}
		s.HeadersFile = path
	}
	if s.HeadersFile != "" && !filepath.IsAbs(s.HeadersFile) {
		s.HeadersFile = filepath.Join(p.DataDir, s.HeadersFile)
	}
	if len(d.Headers) > 0 {
		s.Headers = d.Headers
	}
	if s.LastStatus == "" && s.SHA256 != "" {
		s.LastStatus = "ok"
	}
	return s, nil
}

func LoadMeta(p paths.Paths) (*Meta, error) {
	m := &Meta{Schema: MetaSchema, Subscriptions: map[string]*Sub{}}
	data, err := os.ReadFile(p.SubMeta())
	if err != nil {
		if os.IsNotExist(err) {
			return m, nil
		}
		return nil, errs.Wrap(errs.CodeInternal, err, "read subscriptions/meta.json")
	}
	var raw struct {
		Schema        int                `json:"schema"`
		Subscriptions map[string]diskSub `json:"subscriptions"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, errs.Wrap(errs.CodeCorrupt, err, "subscriptions/meta.json is corrupt")
	}
	for name, d := range raw.Subscriptions {
		sub, nerr := normalizeDiskSub(p, name, d)
		if nerr != nil {
			return nil, errs.Wrap(errs.CodeCorrupt, nerr, "subscriptions/meta.json is invalid")
		}
		m.Subscriptions[name] = sub
	}
	return m, nil
}

func SaveMeta(p paths.Paths, m *Meta) error {
	if m.Subscriptions == nil {
		m.Subscriptions = map[string]*Sub{}
	}
	m.Schema = MetaSchema
	return store.WriteJSON(p.SubMeta(), m, 0o600)
}

func writeHeadersFile(p paths.Paths, name string, headers map[string]string) (string, error) {
	path := p.HeaderFile(name)
	if len(headers) == 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return "", err
		}
		return "", nil
	}
	data, err := json.MarshalIndent(headers, "", "  ")
	if err != nil {
		return "", err
	}
	data = append(data, '\n')
	if err := fsx.AtomicWriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func loadHeadersFor(p paths.Paths, sub *Sub) (map[string]string, error) {
	if sub == nil || sub.HeadersFile == "" {
		if sub != nil && len(sub.Headers) > 0 {
			return sub.Headers, nil
		}
		return nil, nil
	}
	path := sub.HeadersFile
	if !filepath.IsAbs(path) {
		path = filepath.Join(p.DataDir, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, errs.Wrap(errs.CodeInternal, err, "read subscription headers file")
	}
	var headers map[string]string
	if err := json.Unmarshal(data, &headers); err != nil {
		return nil, errs.Wrap(errs.CodeCorrupt, err, "subscription headers file is corrupt")
	}
	return headers, nil
}

// Redacted returns a copy safe for list output. The explicit `sub get` command
// returns the editable raw record because the local controller needs it.
func (s *Sub) Redacted() *Sub {
	c := *s
	if c.SourceType == SourceRemote || strings.Contains(c.URL, "://") {
		c.URL = redact.URL(c.URL)
	}
	if c.LastError != "" {
		c.LastError = redact.String(c.LastError)
	}
	c.Headers = nil
	return &c
}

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

func Get(p paths.Paths, name string) (*Sub, error) {
	meta, err := LoadMeta(p)
	if err != nil {
		return nil, err
	}
	sub, ok := meta.Subscriptions[name]
	if !ok {
		return nil, errs.New(errs.CodeNotFound, "subscription %q not found", name)
	}
	c := *sub
	return &c, nil
}

// HeadersForEdit returns the private custom headers for the local editor only.
// It is never part of sub list/redacted output; values still come from the
// managed 0600 headers file.
func HeadersForEdit(p paths.Paths, name string) (map[string]string, error) {
	meta, err := LoadMeta(p)
	if err != nil {
		return nil, err
	}
	sub, ok := meta.Subscriptions[name]
	if !ok {
		return nil, errs.New(errs.CodeNotFound, "subscription %q not found", name)
	}
	return loadHeadersFor(p, sub)
}

// Migrate persists schema-1 records as schema 2. It also moves legacy inline
// headers to managed 0600 files. It does not touch runtime config or the core.
func Migrate(p paths.Paths) (bool, error) {
	data, err := os.ReadFile(p.SubMeta())
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	var raw struct {
		Schema int `json:"schema"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return false, errs.Wrap(errs.CodeCorrupt, err, "subscriptions/meta.json is corrupt")
	}
	meta, err := LoadMeta(p)
	if err != nil {
		return false, err
	}
	needs := raw.Schema < MetaSchema
	if !needs {
		for _, s := range meta.Subscriptions {
			if len(s.Headers) > 0 {
				needs = true
				break
			}
		}
	}
	if !needs {
		return false, nil
	}
	if err := SaveMeta(p, meta); err != nil {
		return false, err
	}
	return true, nil
}

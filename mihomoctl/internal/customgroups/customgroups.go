// Package customgroups stores the controller-managed custom policy groups
// (config/custom-groups.json). A custom group is a user-defined select group
// whose members the user picks explicitly (PROXY, Smart groups, concrete
// nodes, or every subscription node); routing into it is done by custom
// rules whose action names the group, mirroring NetProxy's decoupled
// group/rule model. The merge overlay generates the group; only its
// default-selected is persisted, as a stub in config/proxy-groups.yaml.
package customgroups

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"unicode"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/paths"
)

const (
	SchemaVersion = 1
	MaxGroups     = 32
	MaxNameLen    = 64
	MaxMembers    = 512
)

// MemberAll is the sentinel member meaning "every subscription node"
// (rendered as use: of all providers). It may only appear alone or with
// group references, never mixed with concrete nodes.
const MemberAll = "*"

// Group is one user-defined policy group. Members are runtime names:
// "PROXY", "Smart · <sub>", a concrete "[<sub>] <node>" name, or MemberAll.
type Group struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Enabled bool     `json:"enabled"`
	Members []string `json:"members"`
}

// File is the on-disk schema.
type File struct {
	Schema int     `json:"schema"`
	Groups []Group `json:"groups"`
}

// Empty returns an empty, valid file value.
func Empty() *File {
	return &File{Schema: SchemaVersion, Groups: []Group{}}
}

// Load reads config/custom-groups.json. Missing file = no custom groups;
// corrupt file fails closed so groups never silently vanish from routing.
func Load(p paths.Paths) (*File, error) {
	path := p.CustomGroupsFile()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Empty(), nil
		}
		return nil, errs.Wrap(errs.CodeInternal, err, "read custom-groups.json")
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return Empty(), nil
	}
	var f File
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if derr := dec.Decode(&f); derr != nil {
		return nil, errs.New(errs.CodeCorrupt, "custom-groups.json is corrupt: %v", derr)
	}
	var trailing any
	if derr := dec.Decode(&trailing); derr == nil {
		return nil, errs.New(errs.CodeCorrupt, "custom-groups.json has trailing data")
	}
	if f.Schema != SchemaVersion {
		return nil, errs.New(errs.CodeCorrupt, "custom-groups.json schema %d is not supported (want %d)", f.Schema, SchemaVersion)
	}
	normalized, nerr := Normalize(f.Groups, nil)
	if nerr != nil {
		return nil, errs.New(errs.CodeCorrupt, "custom-groups.json is invalid: %v", nerr)
	}
	return &File{Schema: SchemaVersion, Groups: normalized}, nil
}

// Save writes the file atomically.
func Save(p paths.Paths, f *File) error {
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return errs.Wrap(errs.CodeInternal, err, "marshal custom-groups.json")
	}
	data = append(data, '\n')
	if werr := fsx.AtomicWriteFile(p.CustomGroupsFile(), data, 0o600); werr != nil {
		return errs.Wrap(errs.CodeInternal, werr, "write custom-groups.json")
	}
	return nil
}

// ReservedNames are names a custom group may never take: built-in exits,
// the top-level group, and the fixed business groups. Callers add
// subscription names and Smart group names via Normalize's reserved set.
var ReservedNames = map[string]bool{
	"PROXY": true, "DIRECT": true, "REJECT": true, "GLOBAL": true,
	"AI": true, "YouTube": true, "GitHub": true, "Google": true,
	"Streaming": true, "Telegram": true,
}

// Normalize validates groups, canonicalizes names/members and enforces
// unique IDs and names. reserved holds extra forbidden names (subscription
// and Smart group names); nil is fine for load-time checks.
func Normalize(groups []Group, reserved map[string]bool) ([]Group, error) {
	if len(groups) > MaxGroups {
		return nil, errs.New(errs.CodeValidate, "too many custom groups: %d (max %d)", len(groups), MaxGroups)
	}
	out := make([]Group, 0, len(groups))
	seenID := map[string]bool{}
	seenName := map[string]bool{}
	for i, raw := range groups {
		g := Group{
			ID:      strings.TrimSpace(raw.ID),
			Name:    strings.TrimSpace(raw.Name),
			Enabled: raw.Enabled,
		}
		if !validID(g.ID) {
			return nil, errs.New(errs.CodeValidate, "group #%d: id %q must be 4-64 chars of [A-Za-z0-9_-]", i+1, g.ID)
		}
		if seenID[g.ID] {
			return nil, errs.New(errs.CodeValidate, "duplicate group id %q", g.ID)
		}
		seenID[g.ID] = true
		if err := ValidateName(g.Name); err != nil {
			return nil, err
		}
		if ReservedNames[g.Name] || reserved[g.Name] {
			return nil, errs.New(errs.CodeValidate, "group name %q is reserved", g.Name)
		}
		if seenName[g.Name] {
			return nil, errs.New(errs.CodeValidate, "duplicate group name %q", g.Name)
		}
		seenName[g.Name] = true
		if len(raw.Members) == 0 {
			return nil, errs.New(errs.CodeValidate, "group %q: pick at least one member", g.Name)
		}
		if len(raw.Members) > MaxMembers {
			return nil, errs.New(errs.CodeValidate, "group %q: too many members: %d (max %d)", g.Name, len(raw.Members), MaxMembers)
		}
		seenMember := map[string]bool{}
		hasAll, hasNode := false, false
		for _, m := range raw.Members {
			m = strings.TrimSpace(m)
			if m == "" || seenMember[m] {
				continue
			}
			if strings.ContainsAny(m, ",\n\r") || hasControl(m) {
				return nil, errs.New(errs.CodeValidate, "group %q: member %q contains illegal characters", g.Name, m)
			}
			if m == "DIRECT" || m == "REJECT" {
				return nil, errs.New(errs.CodeValidate, "group %q: %s cannot be a member (policy groups never bypass silently)", g.Name, m)
			}
			if m == g.Name {
				return nil, errs.New(errs.CodeValidate, "group %q cannot contain itself", g.Name)
			}
			seenMember[m] = true
			g.Members = append(g.Members, m)
			switch {
			case m == MemberAll:
				hasAll = true
			case m == "PROXY" || strings.HasPrefix(m, "Smart · "):
				// group reference
			default:
				hasNode = true
			}
		}
		if len(g.Members) == 0 {
			return nil, errs.New(errs.CodeValidate, "group %q: pick at least one member", g.Name)
		}
		if hasAll && hasNode {
			return nil, errs.New(errs.CodeValidate, "group %q: \"all nodes\" cannot be mixed with concrete nodes", g.Name)
		}
		out = append(out, g)
	}
	return out, nil
}

// ValidateName checks a group name is safe as a mihomo group name and as a
// rule action (no comma, no control characters, bounded length).
func ValidateName(name string) error {
	if name == "" {
		return errs.New(errs.CodeValidate, "group name must not be empty")
	}
	if len([]rune(name)) > MaxNameLen {
		return errs.New(errs.CodeValidate, "group name is longer than %d characters", MaxNameLen)
	}
	if strings.ContainsAny(name, ",") || hasControl(name) {
		return errs.New(errs.CodeValidate, "group name %q contains illegal characters", name)
	}
	if strings.HasPrefix(name, "Smart · ") {
		return errs.New(errs.CodeValidate, "group name %q uses the reserved Smart prefix", name)
	}
	return nil
}

// EnabledNames returns the set of enabled custom group names.
func (f *File) EnabledNames() map[string]bool {
	out := map[string]bool{}
	for _, g := range f.Groups {
		if g.Enabled {
			out[g.Name] = true
		}
	}
	return out
}

func validID(id string) bool {
	if len(id) < 4 || len(id) > 64 {
		return false
	}
	for _, c := range id {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '_', c == '-':
		default:
			return false
		}
	}
	return true
}

func hasControl(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

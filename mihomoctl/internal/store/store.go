// Package store persists revisions and JSON metadata files.
package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
)

type Revisions struct {
	Schema int               `json:"schema"`
	Files  map[string]string `json:"files"`
}

func LoadRevisions(path string) (*Revisions, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &Revisions{Schema: 1, Files: map[string]string{}}, nil
		}
		return nil, errs.Wrap(errs.CodeCorrupt, err, "read revisions")
	}
	var r Revisions
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, errs.Wrap(errs.CodeCorrupt, err, "cache/revisions.json is corrupt; run `mihomoctl merge` to rebuild it")
	}
	if r.Files == nil {
		r.Files = map[string]string{}
	}
	r.Schema = 1
	return &r, nil
}

// Check compares the current content hash with the recorded revision.
func (r *Revisions) Check(name, currentHash string) error {
	if prev, ok := r.Files[name]; ok && prev != "" && prev != currentHash {
		return errs.New(errs.CodeConflict,
			"config/%s changed since the last recorded revision; run `mihomoctl merge` to reload the baseline before patching (or use --force)", name)
	}
	return nil
}

func (r *Revisions) Set(name, currentHash string) { r.Files[name] = currentHash }

func (r *Revisions) Save(path string) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return fsx.AtomicWriteFile(path, append(data, '\n'), 0o644)
}

func ReadJSON(path string, out any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

func WriteJSON(path string, v any, mode os.FileMode) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return fsx.AtomicWriteFile(path, append(data, '\n'), mode)
}

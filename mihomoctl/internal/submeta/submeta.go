// Package submeta exposes a read-only view of subscriptions/meta.json for
// packages (configx, nodesx) that cannot import subx without an import cycle.
package submeta

import (
	"encoding/json"
	"os"
	"sort"

	"mihomoctl/internal/paths"
)

type Subscription struct {
	Enabled bool `json:"enabled"`
}

type State struct {
	Subscriptions map[string]Subscription `json:"subscriptions"`
}

// Load returns the enabled flags of managed subscriptions. The second result is
// false when meta.json does not exist (no subscriptions have been added yet).
func Load(p paths.Paths) (*State, bool, error) {
	data, err := os.ReadFile(p.SubMeta())
	if err != nil {
		if os.IsNotExist(err) {
			return &State{Subscriptions: map[string]Subscription{}}, false, nil
		}
		return nil, false, err
	}
	st := &State{}
	if err := json.Unmarshal(data, st); err != nil {
		return nil, true, err
	}
	if st.Subscriptions == nil {
		st.Subscriptions = map[string]Subscription{}
	}
	return st, true, nil
}

// Names returns the subscription names in stable order.
func (s *State) Names() []string {
	if s == nil {
		return nil
	}
	names := make([]string, 0, len(s.Subscriptions))
	for name := range s.Subscriptions {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

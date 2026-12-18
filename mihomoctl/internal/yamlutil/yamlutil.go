// Package yamlutil performs field-level edits on yaml.v3 Node trees so that
// comments, key order, and unrelated advanced fields survive CLI patches.
package yamlutil

import (
	"bytes"
	"fmt"
	"strconv"

	"gopkg.in/yaml.v3"
)

func Parse(data []byte) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if doc.Kind == 0 {
		// Empty document: use a synthetic empty mapping.
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}}
	}
	return &doc, nil
}

func Root(doc *yaml.Node) (*yaml.Node, error) {
	if doc == nil || len(doc.Content) == 0 {
		return nil, fmt.Errorf("empty YAML document")
	}
	n := doc.Content[0]
	if n.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("YAML root is not a mapping")
	}
	return n, nil
}

func Marshal(doc *yaml.Node) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		_ = enc.Close()
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func KeyIndex(m *yaml.Node, key string) int {
	if m == nil || m.Kind != yaml.MappingNode {
		return -1
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Kind == yaml.ScalarNode && m.Content[i].Value == key {
			return i
		}
	}
	return -1
}

func MapGet(m *yaml.Node, key string) *yaml.Node {
	i := KeyIndex(m, key)
	if i < 0 {
		return nil
	}
	return m.Content[i+1]
}

func MapDelete(m *yaml.Node, key string) {
	i := KeyIndex(m, key)
	if i < 0 {
		return
	}
	m.Content = append(m.Content[:i], m.Content[i+2:]...)
}

// MapSet replaces the value of key while preserving comments on the old node.
func MapSet(m *yaml.Node, key string, value *yaml.Node) {
	if m == nil {
		return
	}
	if value == nil {
		value = NullNode()
	}
	if i := KeyIndex(m, key); i >= 0 {
		old := m.Content[i+1]
		if value.HeadComment == "" {
			value.HeadComment = old.HeadComment
		}
		if value.LineComment == "" {
			value.LineComment = old.LineComment
		}
		if value.FootComment == "" {
			value.FootComment = old.FootComment
		}
		m.Content[i+1] = value
		return
	}
	m.Content = append(m.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		value,
	)
}

// MapEnsure returns the mapping under key, creating it when absent or null.
func MapEnsure(m *yaml.Node, key string) *yaml.Node {
	if v := MapGet(m, key); v != nil && v.Kind == yaml.MappingNode {
		return v
	}
	v := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	MapSet(m, key, v)
	return v
}

// SeqEnsure returns the sequence under key, creating it when absent or null.
func SeqEnsure(m *yaml.Node, key string) *yaml.Node {
	if v := MapGet(m, key); v != nil && v.Kind == yaml.SequenceNode {
		return v
	}
	v := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	MapSet(m, key, v)
	return v
}

func ScalarNode(tag, value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: value}
}

func StrNode(s string) *yaml.Node { return ScalarNode("!!str", s) }
func BoolNode(b bool) *yaml.Node  { return ScalarNode("!!bool", strconv.FormatBool(b)) }
func IntNode(i int) *yaml.Node    { return ScalarNode("!!int", strconv.Itoa(i)) }
func NullNode() *yaml.Node        { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"} }

func StrSeq(items []string) *yaml.Node {
	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, s := range items {
		seq.Content = append(seq.Content, StrNode(s))
	}
	return seq
}

func IntSeq(items []int) *yaml.Node {
	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, i := range items {
		seq.Content = append(seq.Content, IntNode(i))
	}
	return seq
}

// SeqToStr reads a sequence of scalars into strings.
func SeqToStr(n *yaml.Node) []string {
	if n == nil || n.Kind != yaml.SequenceNode {
		return nil
	}
	out := make([]string, 0, len(n.Content))
	for _, it := range n.Content {
		if it.Kind == yaml.ScalarNode {
			out = append(out, it.Value)
		}
	}
	return out
}

func SeqContains(n *yaml.Node, value string) bool {
	for _, s := range SeqToStr(n) {
		if s == value {
			return true
		}
	}
	return false
}

// SeqAppendUnique appends value when not already present.
func SeqAppendUnique(n *yaml.Node, value string) bool {
	if SeqContains(n, value) {
		return false
	}
	n.Content = append(n.Content, StrNode(value))
	return true
}

func SeqRemove(n *yaml.Node, value string) bool {
	if n == nil || n.Kind != yaml.SequenceNode {
		return false
	}
	removed := false
	out := n.Content[:0]
	for _, it := range n.Content {
		if it.Kind == yaml.ScalarNode && it.Value == value {
			removed = true
			continue
		}
		out = append(out, it)
	}
	n.Content = out
	return removed
}

func ScalarValue(n *yaml.Node) string {
	if n == nil || n.Kind != yaml.ScalarNode {
		return ""
	}
	return n.Value
}

// FindGroup locates a proxy-group mapping by name under the document root.
func FindGroup(root *yaml.Node, name string) *yaml.Node {
	groups := MapGet(root, "proxy-groups")
	if groups == nil || groups.Kind != yaml.SequenceNode {
		return nil
	}
	for _, g := range groups.Content {
		if g.Kind == yaml.MappingNode && ScalarValue(MapGet(g, "name")) == name {
			return g
		}
	}
	return nil
}

// FindListener locates a listeners entry by type and optional name.
func FindListener(root *yaml.Node, typ string) *yaml.Node {
	listeners := MapGet(root, "listeners")
	if listeners == nil || listeners.Kind != yaml.SequenceNode {
		return nil
	}
	for _, l := range listeners.Content {
		if l.Kind == yaml.MappingNode && ScalarValue(MapGet(l, "type")) == typ {
			return l
		}
	}
	return nil
}

// DecodeValue decodes a node into generic Go values (map[string]any etc.).
func DecodeValue(n *yaml.Node, out any) error {
	if n == nil {
		return nil
	}
	return n.Decode(out)
}

package yamlutil

import (
	"fmt"
	"slices"

	"go.yaml.in/yaml/v3"
)

// ResolveAlias follows a YAML alias (e.g "*foo") to the node it refers to.
// Any other node is returned as-is.
//
// An alias that refers to one of parents (the mappings and sequences that
// contain it) cannot be expanded, so it is returned unresolved.
func ResolveAlias(node *yaml.Node, parents []*yaml.Node) *yaml.Node {
	resolved := node
	for resolved.Kind == yaml.AliasNode && resolved.Alias != nil {
		resolved = resolved.Alias
	}
	if resolved.Kind == yaml.AliasNode || slices.Contains(parents, resolved) {
		return node
	}
	return resolved
}

// MapScanner iterates over the key/value pairs of a YAML mapping node,
// similar to how [bufio.Scanner] is used:
//
//	scanner := NewMapScanner(node, parents)
//	for scanner.Scan() {
//		key, value := scanner.Key(), scanner.Value()
//	}
//	if err := scanner.Err(); err != nil {
//
// Merge keys (e.g "<<: *defaults") are not returned. The pairs of the merged
// mappings are returned in their place, in the order Helm applies them when
// loading values. A key can therefore be returned more than once: the last
// pair returned for a key is the one Helm keeps.
//
// This differs from the YAML merge key spec, where keys set directly in the
// mapping always win over merged ones. Helm decodes values using
// go.yaml.in/yaml/v2, where a merge key overrides the keys written before it.
type MapScanner struct {
	parents []*yaml.Node
	// stack holds the mappings left to scan. The top one is scanned first.
	stack []mapScannerFrame
	key   *yaml.Node
	value *yaml.Node
	err   error
}

type mapScannerFrame struct {
	node *yaml.Node
	// next is the index in node.Content of the next key to return.
	next int
}

func NewMapScanner(node *yaml.Node, parents []*yaml.Node) *MapScanner {
	return &MapScanner{
		parents: parents,
		stack:   []mapScannerFrame{{node: node}},
	}
}

// Scan advances to the next key/value pair, which is then available through
// [MapScanner.Key] and [MapScanner.Value]. It returns false when there
// are no more pairs or on error, see [MapScanner.Err].
func (s *MapScanner) Scan() bool {
	for len(s.stack) > 0 {
		frame := &s.stack[len(s.stack)-1]
		if frame.next >= len(frame.node.Content) {
			s.stack = s.stack[:len(s.stack)-1]
			continue
		}

		key, value := frame.node.Content[frame.next], frame.node.Content[frame.next+1]
		frame.next += 2
		if !IsMergeKey(key) {
			s.key, s.value = key, value
			return true
		}
		if s.err = s.pushMerged(key, value); s.err != nil {
			s.stack = nil
			return false
		}
	}
	return false
}

// pushMerged pushes the mappings referred to by a merge key to the stack, so
// they are scanned next. When merging a sequence of mappings the earlier ones
// take precedence, so they are pushed first to be scanned last.
func (s *MapScanner) pushMerged(keyNode, valueNode *yaml.Node) error {
	mergeNode := ResolveAlias(valueNode, s.parents)
	sources := []*yaml.Node{mergeNode}
	if mergeNode.Kind == yaml.SequenceNode {
		sources = mergeNode.Content
	}
	for _, source := range sources {
		source = ResolveAlias(source, s.parents)
		if source.Kind == yaml.AliasNode || s.isMerging(source) {
			// alias to one of its own parents, nothing to merge
			continue
		}
		if source.Kind != yaml.MappingNode {
			return fmt.Errorf("merge key %q must be a mapping or a sequence of mappings", keyNode.Value)
		}
		s.stack = append(s.stack, mapScannerFrame{node: source})
	}
	return nil
}

// isMerging returns true when node is the mapping being scanned or one that
// it is merged into.
func (s *MapScanner) isMerging(node *yaml.Node) bool {
	return slices.ContainsFunc(s.stack, func(frame mapScannerFrame) bool {
		// Frames that are not started yet are the mappings merged by the
		// same sequence, which are siblings and not parents.
		return frame.next > 0 && frame.node == node
	})
}

// Key returns the key node of the pair found by the last call to Scan.
func (s *MapScanner) Key() *yaml.Node { return s.key }

// Value returns the value node of the pair found by the last call to Scan.
func (s *MapScanner) Value() *yaml.Node { return s.value }

// Err returns the first error found while scanning, such as a merge key with
// a value that is not a mapping.
func (s *MapScanner) Err() error { return s.err }

// IsMergeKey reports whether node is a YAML merge key ("<<" not quoted).
func IsMergeKey(node *yaml.Node) bool {
	return node.Kind == yaml.ScalarNode && node.Value == "<<" && node.ShortTag() == mergeTag
}

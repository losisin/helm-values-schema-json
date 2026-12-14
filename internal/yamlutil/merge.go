package yamlutil

import (
	"fmt"
	"slices"

	"go.yaml.in/yaml/v3"
)

// MappingKeysInOrder returns the keys of a mapping node in the order they are
// written, replacing each merge key with the keys of the mappings it merges.
// A key can be returned more than once.
func MappingKeysInOrder(node *yaml.Node, parents []*yaml.Node) []string {
	return mappingKeysInOrder(node, parents, nil, nil)
}

// mappingKeysInOrder appends the keys of [MappingKeysInOrder] to keys. The
// visiting stack holds the mappings being listed, to skip a merge key that
// refers back to one of them.
func mappingKeysInOrder(node *yaml.Node, parents, visiting []*yaml.Node, keys []string) []string {
	visiting = append(visiting, node)
	for i := 0; i < len(node.Content); i += 2 {
		keyNode := node.Content[i]
		if !IsMergeKey(keyNode) {
			keys = append(keys, keyNode.Value)
			continue
		}
		mergeNode := ResolveAlias(node.Content[i+1], parents)
		sources := []*yaml.Node{mergeNode}
		if mergeNode.Kind == yaml.SequenceNode {
			sources = mergeNode.Content
		}
		for _, source := range sources {
			source = ResolveAlias(source, parents)
			if source.Kind == yaml.MappingNode && !slices.Contains(visiting, source) {
				keys = mappingKeysInOrder(source, parents, visiting, keys)
			}
		}
	}
	return keys
}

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

// MappingScanner iterates over the key/value pairs of a YAML mapping node,
// similar to how [bufio.Scanner] is used:
//
//	scanner := NewMappingScanner(node, parents)
//	for scanner.Scan() {
//		key, value := scanner.Key(), scanner.Value()
//	}
//	if err := scanner.Err(); err != nil {
//
// Merge keys (e.g "<<: *defaults") are not returned. The pairs of the merged
// mappings are returned in their place, before the pairs set directly in the
// mapping. A key can therefore be returned more than once, always from lowest
// to highest precedence: the last pair returned for a key is the one a YAML
// decoder keeps, no matter where in the mapping the merge key is written.
type MappingScanner struct {
	parents []*yaml.Node
	// stack holds the mappings left to scan. The top one is scanned first.
	stack []mappingScannerFrame
	key   *yaml.Node
	value *yaml.Node
	err   error
}

type mappingScannerFrame struct {
	node *yaml.Node
	// expanded is set once the mappings merged into node were pushed to the stack.
	expanded bool
	// next is the index in node.Content of the next key to return.
	next int
}

func NewMappingScanner(node *yaml.Node, parents []*yaml.Node) *MappingScanner {
	return &MappingScanner{
		parents: parents,
		stack:   []mappingScannerFrame{{node: node}},
	}
}

// Scan advances to the next key/value pair, which is then available through
// [MappingScanner.Key] and [MappingScanner.Value]. It returns false when there
// are no more pairs or on error, see [MappingScanner.Err].
func (s *MappingScanner) Scan() bool {
	for len(s.stack) > 0 {
		frame := &s.stack[len(s.stack)-1]

		// Merged mappings have lower precedence, so they are scanned first.
		if !frame.expanded {
			frame.expanded = true
			if s.err = s.pushMerged(frame.node); s.err != nil {
				s.stack = nil
				return false
			}
			continue
		}

		for frame.next < len(frame.node.Content) {
			key, value := frame.node.Content[frame.next], frame.node.Content[frame.next+1]
			frame.next += 2
			if !IsMergeKey(key) {
				s.key, s.value = key, value
				return true
			}
		}
		s.stack = s.stack[:len(s.stack)-1]
	}
	return false
}

// pushMerged pushes the mappings referred to by the merge keys of node to the
// stack. When merging a sequence of mappings the earlier ones take precedence,
// so they are pushed first to be scanned last.
func (s *MappingScanner) pushMerged(node *yaml.Node) error {
	for i := 0; i < len(node.Content); i += 2 {
		keyNode := node.Content[i]
		if !IsMergeKey(keyNode) {
			continue
		}

		mergeNode := ResolveAlias(node.Content[i+1], s.parents)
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
			s.stack = append(s.stack, mappingScannerFrame{node: source})
		}
	}
	return nil
}

// isMerging returns true when node is the mapping being scanned or one that
// is merged into it and still has its own merge keys being scanned.
func (s *MappingScanner) isMerging(node *yaml.Node) bool {
	return slices.ContainsFunc(s.stack, func(frame mappingScannerFrame) bool {
		return frame.expanded && frame.node == node
	})
}

// Key returns the key node of the pair found by the last call to Scan.
func (s *MappingScanner) Key() *yaml.Node { return s.key }

// Value returns the value node of the pair found by the last call to Scan.
func (s *MappingScanner) Value() *yaml.Node { return s.value }

// Err returns the first error found while scanning, such as a merge key with
// a value that is not a mapping.
func (s *MappingScanner) Err() error { return s.err }

// IsMergeKey reports whether node is a YAML merge key ("<<" not quoted).
func IsMergeKey(node *yaml.Node) bool {
	return node.Kind == yaml.ScalarNode && node.Value == "<<" && node.ShortTag() == mergeTag
}

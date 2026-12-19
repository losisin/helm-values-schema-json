package yamlutil

import (
	"iter"
	"slices"

	"go.yaml.in/yaml/v3"
)

// Pairs iterates over the key/value pairs of a YAML mapping node.
//
// Recursively descends into merge keys ("<<: *foobar"),
// so only the merged key-value pairs are returned.
// A key can be returned more than once if the merged value also contains that key.
// For example:
//
//	x-base: &x-base
//	  replicas: 1
//	  image: nginx
//	app:
//	  <<: *x-base
//	  replicas: 2
//
// will return for "app":
//  1. replicas: 1
//  2. image: nginx
//  3. replicas: 2
//
// This differs from the [YAML merge key spec],
// where keys set directly in the mapping always win over merged ones,
// no matter if they're before or after the "<<: ..." key.
// Helm decodes values using go.yaml.in/yaml/v2,
// where a merge key instead overrides the keys written before it.
//
// Invalid merge keys are skipped. Use it on nodes from [ParseHelmValues],
// which rejects the merge keys that would otherwise be merged forever.
//
// [YAML merge key spec]: https://yaml.org/type/merge.html
func Pairs(node *yaml.Node) iter.Seq2[*yaml.Node, *yaml.Node] {
	return func(yield func(key, value *yaml.Node) bool) {
		yieldPairs(node, yield)
	}
}

// yieldPairs returns false when yield asks to stop.
func yieldPairs(node *yaml.Node, yield func(key, value *yaml.Node) bool) bool {
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		if !IsMergeKey(key) {
			if !yield(key, value) {
				return false
			}
			continue
		}

		merged := []*yaml.Node{value}
		if value.Kind == yaml.SequenceNode {
			merged = value.Content
		}
		// YAML merge keys with arrays are merged backwards, e.g:
		//	<<: [*foo, *bar]
		// should first merge in "*bar", and then "*foo"
		for _, source := range slices.Backward(merged) {
			source = ResolveAlias(source)
			// Pass yield down instead of ranging over Pairs(source),
			// to avoid allocating a new closure per nesting level
			if source.Kind == yaml.MappingNode && !yieldPairs(source, yield) {
				return false
			}
		}
	}
	return true
}

// OverriddenKeyNodes returns the key nodes that will be replaced by [Pairs]
// when it iterates over values from a YAML merge key
func OverriddenKeyNodes(node *yaml.Node) []*yaml.Node {
	if !HasMergeKey(node) {
		return nil
	}
	last := map[string]*yaml.Node{}
	for key := range Pairs(node) {
		last[key.Value] = key
	}
	var replaced []*yaml.Node
	for key := range Pairs(node) {
		if last[key.Value] != key {
			replaced = append(replaced, key)
		}
	}
	return replaced
}

// HasMergeKey reports whether mapping node contains any merge keys.
func HasMergeKey(node *yaml.Node) bool {
	if node.Kind != yaml.MappingNode {
		return false
	}
	for i := 0; i < len(node.Content); i += 2 {
		if IsMergeKey(node.Content[i]) {
			return true
		}
	}
	return false
}

// IsMergeKey reports whether node is a YAML merge key ("<<" not quoted).
func IsMergeKey(node *yaml.Node) bool {
	return node.Kind == yaml.ScalarNode && node.Value == "<<" && node.ShortTag() == mergeTag
}

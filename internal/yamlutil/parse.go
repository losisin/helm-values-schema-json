package yamlutil

import (
	"fmt"
	"slices"

	"go.yaml.in/yaml/v3"
)

// ResolveAlias follows a YAML alias (e.g "*foo") to the node it refers to.
// Any other node is returned as-is.
//
// It does not check for infinite loops,
// but instead assumes the node was already validated by [ParseHelmValues].
func ResolveAlias(node *yaml.Node) *yaml.Node {
	if node.Kind == yaml.AliasNode && node.Alias != nil {
		return node.Alias
	}
	return node
}

// ParseHelmValues parses the first YAML document of a Helm values file, and
// returns its root node, or nil if the file is empty.
//
// Unquoted YAML 1.1 booleans, such as "yes" and "off", are returned as
// booleans, as Helm loads them.
//
// It performs some validation:
//
//   - a merge key ("<<: *foo") that does not refer to a mapping
//   - an alias that refers to a value containing it (infinite loop)
//
// The returned node can therefore be walked with [ResolveAlias] and [Pairs]
// without checking for errors or cycles.
func ParseHelmValues(content []byte) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 {
		return nil, nil
	}
	if err := validateNode(&doc, nil); err != nil {
		return nil, err
	}
	resolveBooleans(doc.Content[0])
	return doc.Content[0], nil
}

// resolveBooleans tags YAML 1.1 booleans as booleans, as Helm reads values with
// go.yaml.in/yaml/v2, while go.yaml.in/yaml/v3 reads them as strings.
// Quoted and "!!str" values have a style, and stay strings.
func resolveBooleans(node *yaml.Node) {
	if node.Kind == yaml.ScalarNode && node.Tag == strTag && node.Style == 0 {
		switch node.Value {
		case "y", "Y", "yes", "Yes", "YES", "on", "On", "ON":
			node.Tag, node.Value = boolTag, "true"
		case "n", "N", "no", "No", "NO", "off", "Off", "OFF":
			node.Tag, node.Value = boolTag, "false"
		}
	}
	for i, child := range node.Content {
		// Keys are left as written, as they name the schema properties
		if node.Kind != yaml.MappingNode || i%2 == 1 {
			resolveBooleans(child)
		}
	}
}

func validateNode(node *yaml.Node, parents []*yaml.Node) error {
	switch node.Kind {
	case yaml.AliasNode:
		// Anchors are defined before their aliases, so an alias can only
		// expand forever by referring to a value that contains it
		if slices.Contains(parents, ResolveAlias(node)) {
			return fmt.Errorf("line %d: alias \"*%s\" must not refer to a value containing it", node.Line, node.Value)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			keyNode := node.Content[i]
			if IsMergeKey(keyNode) && !isValidMergeValue(node.Content[i+1]) {
				return fmt.Errorf("line %d: merge key %q must be a mapping or a sequence of mappings", keyNode.Line, keyNode.Value)
			}
		}
	}
	// Aliases have no content, so each node is only checked where it is written
	parents = append(parents, node)
	for _, child := range node.Content {
		if err := validateNode(child, parents); err != nil {
			return err
		}
	}
	return nil
}

// isValidMergeValue reports whether node can be the value of a merge key.
// Only a sequence written in place is allowed, not an alias to a sequence.
func isValidMergeValue(node *yaml.Node) bool {
	if node.Kind != yaml.SequenceNode {
		return ResolveAlias(node).Kind == yaml.MappingNode
	}
	for _, item := range node.Content {
		if ResolveAlias(item).Kind != yaml.MappingNode {
			return false
		}
	}
	return true
}

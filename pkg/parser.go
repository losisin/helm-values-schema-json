package pkg

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/losisin/helm-values-schema-json/v3/internal/omap"
	"go.yaml.in/yaml/v3"
)

// parser generates a schema from one or more values files.
//
// Add the values files in order using [parser.ParseFiles] or [parser.Parse],
// and then get the merged result from [parser.Finish].
type parser struct {
	useHelmDocs      bool
	schemaRoot       SchemaRoot
	k8sSchemaURL     string
	k8sSchemaVersion string
	baseDir          string
	stdin            io.Reader

	schema *Schema
}

func newParser(config *Config) *parser {
	return &parser{
		useHelmDocs:      config.UseHelmDocs,
		schemaRoot:       config.SchemaRoot,
		k8sSchemaURL:     config.K8sSchemaURL,
		k8sSchemaVersion: config.K8sSchemaVersion,
		baseDir:          config.BaseDir,
		stdin:            os.Stdin,
		schema:           &Schema{},
	}
}

// ParseFiles reads and parses the values files in order,
// where "-" reads from stdin. See [parser.Parse].
func (p *parser) ParseFiles(ctx context.Context, filePaths ...string) error {
	for _, filePath := range filePaths {
		referrer, content, err := readInputFile(p.stdin, filePath, p.baseDir)
		if err != nil {
			return fmt.Errorf("read --values=%q: %w", filePath, err)
		}
		if err := p.Parse(ctx, filePath, referrer, content); err != nil {
			return err
		}
	}
	return nil
}

// Parse parses the content of a values file,
// and merges it into the schema, overriding values from earlier files.
func (p *parser) Parse(ctx context.Context, filePath string, referrer Referrer, content []byte) error {
	// Change Window's CRLF to LF line endings
	// as the YAML parser incorrectly includes them in comments otherwise
	content = bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n"))

	var node yaml.Node
	if err := yaml.Unmarshal(content, &node); err != nil {
		return errors.New("error unmarshalling YAML")
	}

	if len(node.Content) == 0 {
		return nil // Skip empty files
	}

	rootNode := node.Content[0]
	properties := new(omap.Map[string, *Schema])
	required := []string{}

	children, err := p.parseMapping(ctx, parsePtr{}, rootNode, nil)
	if err != nil {
		return fmt.Errorf("parse schema: %w", err)
	}
	for key, schema := range children.All() {
		// Exclude hidden nodes
		if !schema.Hidden {
			properties.Set(key, schema)
			if schema.RequiredByParent {
				required = append(required, key)
			}
		}
	}

	// Create a temporary Schema to merge from the nodes
	tempSchema := &Schema{
		Type:        TypeObject,
		Properties:  properties,
		Required:    required,
		Title:       p.schemaRoot.Title,
		Description: p.schemaRoot.Description,
		ID:          p.schemaRoot.ID,
	}

	tempSchema.SetReferrer(referrer)
	// Set root $ref after updating the referrer on all other $refs
	if p.schemaRoot.Ref != "" {
		tempSchema.Ref = p.schemaRoot.Ref
		tempSchema.RefReferrer = p.schemaRoot.RefReferrer
	}

	// Apply "$ref: $k8s/..." transformation
	if err := updateRefK8sAlias(tempSchema, p.k8sSchemaURL, p.k8sSchemaVersion); err != nil {
		return fmt.Errorf("%s: %w", filePath, err)
	}

	// Merge with existing data
	p.schema = mergeSchemas(p.schema, tempSchema)
	p.schema.Required = uniqueStringAppend(p.schema.Required, required)
	return nil
}

// Finish returns the schema merged from all values files.
func (p *parser) Finish() *Schema {
	return p.schema
}

// parseNode generates the schema of a YAML node. The parents stack holds the
// mapping and sequence nodes currently being parsed, used to detect YAML
// aliases that refer to one of their own parents.
func (p *parser) parseNode(ctx context.Context, ptr parsePtr, keyNode, valNode *yaml.Node, parents []*yaml.Node) (*Schema, error) {
	// Comments are read from the node as written, so "*alias # @schema ..." works,
	// while the schema is generated from the value the alias points to.
	commentNode := valNode
	valNode = resolveAlias(valNode, parents)

	// Push this node to the parents of its children, so an alias inside it
	// that points back to it (e.g "a: &a {self: *a}") is left unresolved
	// instead of recursing forever. Siblings do not see each other, so the
	// ones reusing the same anchor (e.g "a: *x" and "b: *x") still expand.
	if valNode.Kind == yaml.MappingNode || valNode.Kind == yaml.SequenceNode {
		parents = append(parents, valNode)
	}

	schema := &Schema{HasNonNullValue: !isNullNode(valNode)}

	var orderedMapProperties []*Schema

	switch valNode.Kind {
	case yaml.MappingNode:
		children, err := p.parseMapping(ctx, ptr, valNode, parents)
		if err != nil {
			return nil, err
		}

		orderedMapProperties = make([]*Schema, 0, children.Len())
		properties := omap.New[string, *Schema](children.Len())
		required := []string{}
		for key, childSchema := range children.All() {
			// Exclude hidden child schemas
			if !childSchema.Hidden {
				if childSchema.SkipProperties && childSchema.Type.IsObject() {
					childSchema.Properties = nil
				}
				orderedMapProperties = append(orderedMapProperties, childSchema)
				properties.Set(key, childSchema)
				if childSchema.RequiredByParent {
					required = append(required, key)
				}
			}
		}

		schema.Type = TypeObject
		schema.Properties = properties

		if len(required) > 0 {
			schema.Required = required
		}

	case yaml.SequenceNode:
		schema.Type = TypeArray

		mergedItemSchema := &Schema{}
		hasItems := false

		for i, itemNode := range valNode.Content {
			itemSchema, err := p.parseNode(ctx, ptr.item(i), nil, itemNode, parents)
			if err != nil {
				return nil, err
			}
			if itemSchema != nil && !itemSchema.Hidden {
				mergedItemSchema = mergeSchemas(mergedItemSchema, itemSchema)
				hasItems = true
			}
		}

		if hasItems {
			schema.Items = mergedItemSchema
		}

	case yaml.ScalarNode:
		typ := getScalarType(valNode.ShortTag())
		// treat "foo: null" as "allow any value" instead of "only allow null"
		// using "!=" instead of "![Type.IsNull]" to avoid filtering out potential multi-type
		if typ != TypeNull {
			schema.Type = typ
		}
	}

	schemaComments, helmDocsComments := getComments(keyNode, commentNode, p.useHelmDocs)

	if p.useHelmDocs {
		helmDocs, err := ParseHelmDocsComment(helmDocsComments)
		if err != nil {
			return nil, fmt.Errorf("%s: parse helm-docs comment: %w", ptr.values, err)
		}
		if len(helmDocs.Path) == 0 || ptr.values.Equals(Ptr(helmDocs.Path)) {
			schema.Description = helmDocs.Description
		}
	}

	if err := processComment(schema, schemaComments, valNode); err != nil {
		return nil, fmt.Errorf("%s: parse @schema comments: %w", ptr.values, err)
	}

	if schema.SkipProperties && schema.Type.IsObject() {
		schema.Properties = nil
	} else if schema.MergeProperties && len(orderedMapProperties) > 0 {
		result := orderedMapProperties[0]
		for _, prop := range orderedMapProperties[1:] {
			result = mergeSchemas(result, prop)
		}
		schema.AdditionalProperties = result
		schema.Properties = nil
	}

	return schema, nil
}

// parseMapping parses the key/value pairs of a YAML mapping node, including
// the ones from merge keys (e.g "<<: *defaults"), and returns the schema of
// each key, hidden ones included, in the order they are written.
func (p *parser) parseMapping(ctx context.Context, ptr parsePtr, node *yaml.Node, parents []*yaml.Node) (*omap.Map[string, *Schema], error) {
	children := omap.New[string, *Schema](len(node.Content) / 2)
	scanner := newMappingScanner(node, parents)
	for scanner.Scan() {
		keyNode, valNode := scanner.Key(), scanner.Value()
		schema, err := p.parseNode(ctx, ptr.prop(keyNode.Value), keyNode, valNode, parents)
		if err != nil {
			return nil, err
		}

		// With merge keys the same key can be scanned more than once.
		// Keep the "@schema" annotations of the earlier ones, while the
		// last one wins on conflicts. "@schema hidden" is not merged, as
		// it is only about the key it is written on: the last one decides.
		if previous, ok := children.TryGet(keyNode.Value); ok {
			hidden := schema.Hidden
			schema = mergeSchemas(previous, schema)
			schema.Hidden = hidden
		}
		children.Set(keyNode.Value, schema)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", ptr.values, err)
	}

	// The scanner returns the keys in precedence order, but the schema should
	// list them in the order they are written, with the merged keys at the
	// position of their merge key.
	ordered := omap.New[string, *Schema](children.Len())
	for _, key := range mappingKeysInOrder(node, parents, nil, nil) {
		if schema, ok := children.TryGet(key); ok && !ordered.Has(key) {
			ordered.Set(key, schema)
		}
	}
	return ordered, nil
}

// mappingKeysInOrder returns the keys of a mapping node in the order they are
// written, replacing each merge key with the keys of the mappings it merges.
// The visiting stack holds the mappings being listed, to skip a merge key that
// refers back to one of them.
func mappingKeysInOrder(node *yaml.Node, parents, visiting []*yaml.Node, keys []string) []string {
	visiting = append(visiting, node)
	for i := 0; i < len(node.Content); i += 2 {
		keyNode := node.Content[i]
		if !isMergeKey(keyNode) {
			keys = append(keys, keyNode.Value)
			continue
		}
		mergeNode := resolveAlias(node.Content[i+1], parents)
		sources := []*yaml.Node{mergeNode}
		if mergeNode.Kind == yaml.SequenceNode {
			sources = mergeNode.Content
		}
		for _, source := range sources {
			source = resolveAlias(source, parents)
			if source.Kind == yaml.MappingNode && !slices.Contains(visiting, source) {
				keys = mappingKeysInOrder(source, parents, visiting, keys)
			}
		}
	}
	return keys
}

// isNullNode reports whether the YAML node is a null value, such as "null", "~", or empty.
func isNullNode(node *yaml.Node) bool {
	return node.Kind == yaml.ScalarNode && node.ShortTag() == "!!null"
}

// parsePtr is the location of a YAML node, both in the values file and in
// the generated schema.
type parsePtr struct {
	// Path in the values file, such as "records/0/name".
	// Used in error messages.
	values Ptr
	// Path in the generated schema, such as
	// "properties/records/items/properties/name".
	schema Ptr
}

func (p parsePtr) prop(name string) parsePtr {
	return parsePtr{
		values: p.values.Prop(name),
		schema: p.schema.Prop("properties", name),
	}
}

func (p parsePtr) item(index int) parsePtr {
	return parsePtr{
		values: p.values.Item(index),
		schema: p.schema.Prop("items"),
	}
}

// resolveAlias follows a YAML alias (e.g "*foo") to the node it refers to.
// Any other node is returned as-is.
//
// An alias that refers to one of its own parents cannot be expanded, so it is
// returned unresolved and parsed as a value of unknown type, which can still be
// typed with a "# @schema type:..." comment.
func resolveAlias(node *yaml.Node, parents []*yaml.Node) *yaml.Node {
	resolved := node
	for resolved.Kind == yaml.AliasNode && resolved.Alias != nil {
		resolved = resolved.Alias
	}
	if resolved.Kind == yaml.AliasNode || slices.Contains(parents, resolved) {
		return node
	}
	return resolved
}

// mappingScanner iterates over the key/value pairs of a YAML mapping node,
// similar to how [bufio.Scanner] is used:
//
//	scanner := newMappingScanner(node, parents)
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
type mappingScanner struct {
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

func newMappingScanner(node *yaml.Node, parents []*yaml.Node) *mappingScanner {
	return &mappingScanner{
		parents: parents,
		stack:   []mappingScannerFrame{{node: node}},
	}
}

// Scan advances to the next key/value pair, which is then available through
// [mappingScanner.Key] and [mappingScanner.Value]. It returns false when there
// are no more pairs or on error, see [mappingScanner.Err].
func (s *mappingScanner) Scan() bool {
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
			if !isMergeKey(key) {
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
func (s *mappingScanner) pushMerged(node *yaml.Node) error {
	for i := 0; i < len(node.Content); i += 2 {
		keyNode := node.Content[i]
		if !isMergeKey(keyNode) {
			continue
		}

		mergeNode := resolveAlias(node.Content[i+1], s.parents)
		sources := []*yaml.Node{mergeNode}
		if mergeNode.Kind == yaml.SequenceNode {
			sources = mergeNode.Content
		}
		for _, source := range sources {
			source = resolveAlias(source, s.parents)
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
func (s *mappingScanner) isMerging(node *yaml.Node) bool {
	return slices.ContainsFunc(s.stack, func(frame mappingScannerFrame) bool {
		return frame.expanded && frame.node == node
	})
}

// Key returns the key node of the pair found by the last call to Scan.
func (s *mappingScanner) Key() *yaml.Node { return s.key }

// Value returns the value node of the pair found by the last call to Scan.
func (s *mappingScanner) Value() *yaml.Node { return s.value }

// Err returns the first error found while scanning, such as a merge key with
// a value that is not a mapping.
func (s *mappingScanner) Err() error { return s.err }

func isMergeKey(node *yaml.Node) bool {
	return node.Kind == yaml.ScalarNode && node.Value == "<<" && node.ShortTag() == "!!merge"
}

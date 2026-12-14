package pkg

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/losisin/helm-values-schema-json/v3/internal/omap"
	"github.com/losisin/helm-values-schema-json/v3/internal/yamlutil"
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
	tasks  []deferredTask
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
		// Hidden nodes are kept until all files are merged, see [parser.Finish]
		properties.Set(key, schema)
		if schema.RequiredByParent {
			required = append(required, key)
		}
		if schema.Hidden != nil {
			p.deferTask(taskRemoveHidden, nil)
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
//
// This also runs the deferred tasks, such as removing hidden properties,
// as those annotations apply to all values files and not only the file
// they are written in.
func (p *parser) Finish() *Schema {
	p.runDeferredTasks(p.schema)
	return p.schema
}

// parseNode generates the schema of a YAML node. The parents stack holds the
// mapping and sequence nodes currently being parsed, used to detect YAML
// aliases that refer to one of their own parents.
func (p *parser) parseNode(ctx context.Context, ptr parsePtr, keyNode, valNode *yaml.Node, parents []*yaml.Node) (*Schema, error) {
	// Comments are read from the node as written, so "*alias # @schema ..." works,
	// while the schema is generated from the value the alias points to.
	commentNode := valNode
	valNode = yamlutil.ResolveAlias(valNode, parents)

	// Push this node to the parents of its children, so an alias inside it
	// that points back to it (e.g "a: &a {self: *a}") is left unresolved
	// instead of recursing forever. Siblings do not see each other, so the
	// ones reusing the same anchor (e.g "a: *x" and "b: *x") still expand.
	if valNode.Kind == yaml.MappingNode || valNode.Kind == yaml.SequenceNode {
		parents = append(parents, valNode)
	}

	schema := &Schema{HasNonNullValue: !isNullNode(valNode)}

	switch valNode.Kind {
	case yaml.MappingNode:
		children, err := p.parseMapping(ctx, ptr, valNode, parents)
		if err != nil {
			return nil, err
		}

		properties := omap.New[string, *Schema](children.Len())
		required := []string{}
		for key, childSchema := range children.All() {
			// Hidden nodes are kept until all files are merged, see [parser.Finish]
			properties.Set(key, childSchema)
			if childSchema.RequiredByParent {
				required = append(required, key)
			}
			if childSchema.Hidden != nil {
				p.deferTask(taskRemoveHidden, ptr.schema)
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
			// Hiding a list item only hides that one item,
			// so it is not deferred like hidden properties are
			if !isTrue(itemSchema.Hidden) {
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

	if schema.DefaultShorthand || schema.ConstShorthand {
		p.deferTask(taskStripHiddenValues, ptr.schema)
	}
	if schema.SkipProperties != nil {
		p.deferTask(taskSkipProperties, ptr.schema)
	}
	if schema.MergeProperties != nil {
		p.deferTask(taskMergeProperties, ptr.schema)
	}

	return schema, nil
}

// parseMapping parses the key/value pairs of a YAML mapping node, including
// the ones from merge keys (e.g "<<: *defaults"), and returns the schema of
// each key, hidden ones included, in the order they are written.
func (p *parser) parseMapping(ctx context.Context, ptr parsePtr, node *yaml.Node, parents []*yaml.Node) (*omap.Map[string, *Schema], error) {
	children := omap.New[string, *Schema](len(node.Content) / 2)
	scanner := yamlutil.NewMappingScanner(node, parents)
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

	// The scanner returns the keys in precedence order, so that the last pair of
	// a key is the one that wins. This is not always the order they are written
	// in: a key set directly wins over a merged key even when it is written
	// before the merge key. For example, with "{replicas: 2, <<: *base}" the
	// scanner returns base's "replicas" first and then "replicas: 2".
	// The schema should list the keys in the order they are written, with the
	// merged keys at the position of their merge key.
	ordered := omap.New[string, *Schema](children.Len())
	for _, key := range yamlutil.MappingKeysInOrder(node, parents) {
		if schema, ok := children.TryGet(key); ok && !ordered.Has(key) {
			ordered.Set(key, schema)
		}
	}
	return ordered, nil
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

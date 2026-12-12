package pkg

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"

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

	for i := 0; i < len(rootNode.Content); i += 2 {
		keyNode := rootNode.Content[i]
		valNode := rootNode.Content[i+1]
		schema, err := p.parseNode(ctx, parsePtr{}.prop(keyNode.Value), keyNode, valNode)
		if err != nil {
			return fmt.Errorf("parse schema: %w", err)
		}

		// Exclude hidden nodes
		if schema != nil && !schema.Hidden {
			properties.Set(keyNode.Value, schema)
			if schema.RequiredByParent {
				required = append(required, keyNode.Value)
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

func (p *parser) parseNode(ctx context.Context, ptr parsePtr, keyNode, valNode *yaml.Node) (*Schema, error) {
	schema := &Schema{HasNonNullValue: !isNullNode(valNode)}

	var orderedMapProperties []*Schema

	switch valNode.Kind {
	case yaml.MappingNode:
		orderedMapProperties = make([]*Schema, 0, len(valNode.Content)/2)
		properties := omap.New[string, *Schema](len(valNode.Content) / 2)
		required := []string{}
		for i := 0; i < len(valNode.Content); i += 2 {
			childKeyNode := valNode.Content[i]
			childValNode := valNode.Content[i+1]
			childSchema, err := p.parseNode(ctx, ptr.prop(childKeyNode.Value), childKeyNode, childValNode)
			if err != nil {
				return nil, err
			}

			// Exclude hidden child schemas
			if childSchema != nil && !childSchema.Hidden {
				if childSchema.SkipProperties && childSchema.Type.IsObject() {
					childSchema.Properties = nil
				}
				orderedMapProperties = append(orderedMapProperties, childSchema)
				properties.Set(childKeyNode.Value, childSchema)
				if childSchema.RequiredByParent {
					required = append(required, childKeyNode.Value)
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
			itemSchema, err := p.parseNode(ctx, ptr.item(i), nil, itemNode)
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

	schemaComments, helmDocsComments := getComments(keyNode, valNode, p.useHelmDocs)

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

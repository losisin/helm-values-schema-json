package pkg

import (
	"bytes"
	"context"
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
	k8sSchemaURL     string
	k8sSchemaVersion string
	baseDir          string
	stdin            io.Reader

	schema *Schema
	tasks  []deferredTask
	// Referrer of the values file being parsed, used to resolve its relative "$ref"
	referrer Referrer
}

func newParser(config *Config) *parser {
	return &parser{
		useHelmDocs:      config.UseHelmDocs,
		k8sSchemaURL:     config.K8sSchemaURL,
		k8sSchemaVersion: config.K8sSchemaVersion,
		baseDir:          config.BaseDir,
		stdin:            os.Stdin,
		schema: &Schema{
			Type:        TypeObject,
			Title:       config.SchemaRoot.Title,
			Description: config.SchemaRoot.Description,
			ID:          config.SchemaRoot.ID,
			Ref:         config.SchemaRoot.Ref,
			RefReferrer: config.SchemaRoot.RefReferrer,
		},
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

	rootNode, err := yamlutil.ParseHelmValues(content)
	if err != nil {
		return fmt.Errorf("error unmarshalling YAML: %w", err)
	}
	if rootNode != nil { // Empty files have no root node
		p.referrer = referrer
		if err := p.parseProperties(ctx, parsePtr{}, rootNode, p.schema); err != nil {
			return fmt.Errorf("parse schema: %w", err)
		}
	}

	// Apply "$ref: $k8s/..." transformation.
	// Already transformed refs from earlier files are left as-is.
	if err := updateRefK8sAlias(p.schema, p.k8sSchemaURL, p.k8sSchemaVersion); err != nil {
		return fmt.Errorf("%s: %w", filePath, err)
	}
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

func (p *parser) parseNode(ctx context.Context, ptr parsePtr, keyNode, valNode *yaml.Node, dest *Schema) (*Schema, error) {
	annotations, err := p.parseAnnotations(ptr, keyNode, valNode)
	if err != nil {
		return nil, err
	}
	return p.parseValue(ctx, ptr, valNode, annotations, dest)
}

// parseAnnotations returns the schema described by the comments on a key or list item.
func (p *parser) parseAnnotations(ptr parsePtr, keyNode, valNode *yaml.Node) (*Schema, error) {
	// Comments are read from the node as written, so "*alias # @schema ..." works,
	// while the schema is generated from the value the alias points to.
	schemaComments, helmDocsComments := getComments(keyNode, valNode, p.useHelmDocs)
	valNode = yamlutil.ResolveAlias(valNode)

	annotations := &Schema{}

	if p.useHelmDocs {
		helmDocs, err := ParseHelmDocsComment(helmDocsComments)
		if err != nil {
			return nil, fmt.Errorf("%s: parse helm-docs comment: %w", ptr.values, err)
		}
		if len(helmDocs.Path) == 0 || ptr.values.Equals(Ptr(helmDocs.Path)) {
			annotations.Description = helmDocs.Description
		}
	}

	if err := processComment(annotations, schemaComments, valNode); err != nil {
		return nil, fmt.Errorf("%s: parse @schema comments: %w", ptr.values, err)
	}
	annotations.SetReferrer(p.referrer)
	return annotations, nil
}

func (p *parser) parseValue(ctx context.Context, ptr parsePtr, valNode *yaml.Node, annotations, dest *Schema) (*Schema, error) {
	valNode = yamlutil.ResolveAlias(valNode)

	dest = mergeSchemas(dest, &Schema{HasNonNullValue: !isNullNode(valNode)})

	switch valNode.Kind {
	case yaml.MappingNode:
		dest.Type = TypeObject
		if err := p.parseProperties(ctx, ptr, valNode, dest); err != nil {
			return nil, err
		}

	case yaml.SequenceNode:
		dest.Type = TypeArray
		if err := p.parseItems(ctx, ptr, valNode, dest); err != nil {
			return nil, err
		}

	case yaml.ScalarNode:
		typ := getScalarType(valNode.ShortTag())
		// treat "foo: null" as "allow any value" instead of "only allow null"
		// using "!=" instead of "![Type.IsNull]" to avoid filtering out potential multi-type
		if typ != TypeNull {
			dest.Type = typ
		}
	}

	// Merged last, so annotations override the inferred schema
	dest = mergeSchemas(dest, annotations)

	if annotations.DefaultShorthand || annotations.ConstShorthand {
		p.deferTask(taskStripHiddenValues, ptr.schema)
	}
	if annotations.SkipProperties != nil {
		p.deferTask(taskSkipProperties, ptr.schema)
	}
	if annotations.MergeProperties != nil {
		p.deferTask(taskMergeProperties, ptr.schema)
	}

	return dest, nil
}

func (p *parser) parseProperties(ctx context.Context, ptr parsePtr, valNode *yaml.Node, dest *Schema) error {
	if dest.Properties == nil {
		dest.Properties = omap.New[string, *Schema](len(valNode.Content) / 2)
	}

	// Properties from this mapping, in the order they appear in it
	properties := omap.New[string, *Schema](len(valNode.Content) / 2)
	for keyNode, childValNode := range yamlutil.Pairs(valNode) {
		// Merge keys (e.g "<<: *foo") can repeat a key
		childSchema, err := p.parseNode(ctx, ptr.prop(keyNode.Value), keyNode, childValNode, dest.Properties.Get(keyNode.Value))
		if err != nil {
			return err
		}

		// Hidden nodes are kept until all files are merged, see [parser.Finish]
		dest.Properties.Set(keyNode.Value, childSchema)
		properties.Set(keyNode.Value, childSchema)
		if childSchema.Hidden != nil {
			p.deferTask(taskRemoveHidden, ptr.schema)
		}
	}

	// Collected after the loop, as "yamlutil.Pairs" may repeat keys but "required" must not
	var required []string
	for key, childSchema := range properties.All() {
		if childSchema.RequiredByParent {
			required = append(required, key)
		}
	}
	dest.Required = uniqueStringAppend(dest.Required, required)
	return nil
}

func (p *parser) parseItems(ctx context.Context, ptr parsePtr, valNode *yaml.Node, dest *Schema) error {
	for i, itemNode := range valNode.Content {
		annotations, err := p.parseAnnotations(ptr.item(i), nil, itemNode)
		if err != nil {
			return err
		}

		// Hiding a list item only hides that one item, so it is not deferred
		// like hidden properties are, and is only parsed to report its errors
		if isTrue(annotations.Hidden) {
			if _, err := p.parseValue(ctx, ptr.item(i), itemNode, annotations, nil); err != nil {
				return err
			}
			continue
		}

		itemSchema, err := p.parseValue(ctx, ptr.item(i), itemNode, annotations, dest.Items)
		if err != nil {
			return err
		}
		dest.Items = itemSchema
	}
	return nil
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

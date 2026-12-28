package pkg

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/losisin/helm-values-schema-json/v3/internal/clilog"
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

			PatternProperties: config.SchemaRoot.PatternProperties,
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
	p.finishSchema(p.schema)
	return p.schema
}

func (p *parser) finishSchema(schema *Schema) {
	resolveInferredTypes(schema)
	requireProperties(schema)
	p.runDeferredTasks(schema)
}

func (p *parser) parseNode(ctx context.Context, ptr parsePtr, keyNode, valNode *yaml.Node, dest *Schema) (*Schema, error) {
	return p.parseNodeOrReplace(ctx, ptr, keyNode, valNode, dest, false)
}

// parseNodeOrReplace conditionally replaces the parsed value instead of merging it in.
//
// For a replaced pair, such as "name" in "{name: foo, <<: *defaults}",
// we only care about its annotation comments and not its value,
// as YAML (and Helm) does shallow merges on YAML merge keys.
func (p *parser) parseNodeOrReplace(ctx context.Context, ptr parsePtr, keyNode, valNode *yaml.Node, dest *Schema, replaced bool) (*Schema, error) {
	if dest == nil {
		dest = &Schema{}
	}
	// Annotations are applied first, so they are known when parsing the value
	if err := p.parseAnnotations(ctx, ptr, keyNode, valNode, dest); err != nil {
		return nil, err
	}
	valueDest := dest
	if replaced {
		valueDest = &Schema{} // only parsed to report its errors
	}
	if err := p.parseValue(ctx, ptr, valNode, valueDest); err != nil {
		return nil, err
	}
	return dest, nil
}

// parseAnnotations applies the comments on a key or list item onto the schema.
func (p *parser) parseAnnotations(ctx context.Context, ptr parsePtr, keyNode, valNode *yaml.Node, dest *Schema) error {
	// Comments are read from the node as written, so "*alias # @schema ..." works,
	// while the schema is generated from the value the alias points to.
	schemaComments, helmDocsComments := getComments(keyNode, valNode, p.useHelmDocs)
	valNode = yamlutil.ResolveAlias(valNode)

	if p.useHelmDocs {
		helmDocs, err := ParseHelmDocsComment(helmDocsComments)
		if err != nil {
			return fmt.Errorf("%s: parse helm-docs comment: %w", ptr.values, err)
		}
		if helmDocs.Description != "" && (len(helmDocs.Path) == 0 || ptr.values.Equals(Ptr(helmDocs.Path))) {
			dest.Description = helmDocs.Description
		}
	}

	mergeProperties := dest.MergeProperties
	if err := processComment(dest, schemaComments, valNode, p.referrer); err != nil {
		return fmt.Errorf("%s: parse @schema comments: %w", ptr.values, err)
	}
	p.ignoreLateMergeProperties(ctx, ptr, dest, mergeProperties)
	p.ignoreLateInfer(ctx, ptr, dest)
	return nil
}

func (p *parser) ignoreLateMergeProperties(ctx context.Context, ptr parsePtr, dest *Schema, before *bool) {
	var msg string
	switch {
	case isTrue(before) && !isTrue(dest.MergeProperties):
		msg = `ignoring "mergeProperties: false", as earlier values of this key were already merged`
	case !isTrue(before) && isTrue(dest.MergeProperties) && dest.Properties.Len() > 0:
		msg = `ignoring "mergeProperties", as earlier values of this key were not merged; add it where the key first appears`
	default:
		return // it's valid
	}
	clilog.FromContext(ctx).WarnContext(ctx, "", "ptr", ptr.values.String(), "error", errors.New(msg))
	dest.MergeProperties = before // revert annotation
}

func (p *parser) ignoreLateInfer(ctx context.Context, ptr parsePtr, dest *Schema) {
	// Null values add no schema that a "$ref" could conflict with
	if dest.ShouldInfer() || dest.inferredType.Without(TypeNull) == TypeUnset {
		return // it's valid
	}
	msg := `ignoring "$ref" for inferring the schema, as earlier values of this key were already inferred; add it where the key first appears`
	if dest.Infer != nil {
		msg = `ignoring "infer: false", as earlier values of this key were already inferred; add it where the key first appears`
	}
	clilog.FromContext(ctx).WarnContext(ctx, "", "ptr", ptr.values.String(), "error", errors.New(msg))
	dest.Infer = new(true) // keep inferring, like the earlier values
}

func (p *parser) parseValue(ctx context.Context, ptr parsePtr, valNode *yaml.Node, dest *Schema) error {
	valNode = yamlutil.ResolveAlias(valNode)

	dest.HasNonNullValue = dest.HasNonNullValue || !isNullNode(valNode)
	dest.hasObjectValue = dest.hasObjectValue || valNode.Kind == yaml.MappingNode

	if dest.ShouldInfer() {
		if err := p.inferValue(ctx, ptr, valNode, dest); err != nil {
			return err
		}
	} else {
		if err := checkForInvalidInfer(ctx, ptr.values, ptr.values, valNode); err != nil {
			return err
		}
	}

	if dest.DefaultShorthand || dest.ConstShorthand {
		p.deferTask(taskStripHiddenValues, ptr.schema)
	}
	if dest.SkipProperties != nil {
		p.deferTask(taskSkipProperties, ptr.schema)
	}
	return nil
}

// inferValue adds the type, properties, and items of the value to the schema.
func (p *parser) inferValue(ctx context.Context, ptr parsePtr, valNode *yaml.Node, dest *Schema) error {
	switch valNode.Kind {
	case yaml.MappingNode:
		dest.inferredType = dest.inferredType.With(TypeObject)
		if isTrue(dest.MergeProperties) {
			if err := p.parseMergeProperties(ctx, ptr, valNode, dest); err != nil {
				return err
			}
		} else if err := p.parseProperties(ctx, ptr, valNode, dest); err != nil {
			return err
		}

	case yaml.SequenceNode:
		dest.inferredType = dest.inferredType.With(TypeArray)
		if err := p.parseItems(ctx, ptr, valNode, dest); err != nil {
			return err
		}

	case yaml.ScalarNode:
		dest.inferredType = dest.inferredType.With(getScalarType(valNode.ShortTag()))
	}
	return nil
}

func (p *parser) parseProperties(ctx context.Context, ptr parsePtr, valNode *yaml.Node, dest *Schema) error {
	if dest.Properties == nil {
		dest.Properties = omap.New[string, *Schema](len(valNode.Content) / 2)
	}
	replaced := yamlutil.OverriddenKeyNodes(valNode)
	for keyNode, childValNode := range yamlutil.Pairs(valNode) {
		// Merge keys (e.g "<<: *foo") can repeat a key
		childSchema, err := p.parseNodeOrReplace(ctx, ptr.prop(keyNode.Value), keyNode, childValNode, dest.Properties.Get(keyNode.Value), slices.Contains(replaced, keyNode))
		if err != nil {
			return err
		}

		// Hidden nodes are kept until all files are merged, see [parser.Finish]
		dest.Properties.Set(keyNode.Value, childSchema)
		if childSchema.Hidden != nil {
			p.deferTask(taskRemoveHidden, ptr.schema)
		}
	}
	return nil
}

// parseMergeProperties parses property when "# @schema mergeProperties: true"
func (p *parser) parseMergeProperties(ctx context.Context, ptr parsePtr, valNode *yaml.Node, dest *Schema) error {
	replaced := yamlutil.OverriddenKeyNodes(valNode)
	for keyNode, childValNode := range yamlutil.Pairs(valNode) {
		hidden, err := p.trackMergedHidden(ptr, keyNode, childValNode, dest)
		if err != nil {
			return err
		}
		childPtr := ptr.mergedProp(keyNode.Value)

		if hidden {
			// Only parsed to report its errors
			if _, err := p.parseNode(ctx, childPtr, keyNode, childValNode, nil); err != nil {
				return err
			}
			continue
		}

		childSchema, err := p.parseNodeOrReplace(ctx, childPtr, keyNode, childValNode, dest.AdditionalProperties, slices.Contains(replaced, keyNode))
		if err != nil {
			return err
		}
		dest.AdditionalProperties = childSchema
	}
	return nil
}

// trackMergedHidden remembers which keys of a merged map are hidden,
// so they stay hidden in later values, and reports whether the key is hidden.
func (p *parser) trackMergedHidden(ptr parsePtr, keyNode, valNode *yaml.Node, dest *Schema) (bool, error) {
	key := keyNode.Value
	hidden, err := isHiddenByAnnotationComment(keyNode, valNode)
	if err != nil {
		return false, fmt.Errorf("%s: parse @schema comments: %w", ptr.values.Prop(key), err)
	}
	if hidden != nil {
		if dest.hiddenAdditionalProperties == nil {
			dest.hiddenAdditionalProperties = map[string]bool{}
		}
		dest.hiddenAdditionalProperties[key] = *hidden
	}
	return dest.hiddenAdditionalProperties[key], nil
}

func (p *parser) parseItems(ctx context.Context, ptr parsePtr, valNode *yaml.Node, dest *Schema) error {
	for i, itemNode := range valNode.Content {
		hidden, err := isHiddenByAnnotationComment(nil, itemNode)
		if err != nil {
			return fmt.Errorf("%s: parse @schema comments: %w", ptr.values.Item(i), err)
		}

		// Hiding a list item only hides that one item, so it is not deferred
		// like hidden properties are, and is only parsed to report its errors
		if isTrue(hidden) {
			if _, err := p.parseNode(ctx, ptr.item(i), nil, itemNode, nil); err != nil {
				return err
			}
			continue
		}

		itemSchema, err := p.parseNode(ctx, ptr.item(i), nil, itemNode, dest.Items)
		if err != nil {
			return err
		}
		dest.Items = itemSchema
	}
	return nil
}

// resolveInferredTypes sets the type of each schema to its inferred type,
// unless the type was annotated.
func resolveInferredTypes(schema *Schema) {
	for _, sub := range schema.Subschemas {
		resolveInferredTypes(sub)
	}
	inferred := schema.inferredType
	// treat "foo: null" as "allow any value" instead of "only allow null"
	if inferred == TypeNull {
		inferred = TypeUnset
	}
	if inferred.IsNumber() {
		inferred = inferred.Without(TypeInteger) // "number" already includes integers
	}
	schema.Type = cmp.Or(schema.Type, inferred)
	schema.inferredType = TypeUnset
}

// requireProperties adds the properties annotated with "# @schema required"
// to "required", and lists "required" in the order of the properties.
func requireProperties(schema *Schema) {
	for _, sub := range schema.Subschemas {
		requireProperties(sub)
	}
	if schema.Properties.Len() == 0 {
		return
	}

	for key, prop := range schema.Properties.All() {
		if prop != nil && prop.RequiredByParent && !slices.Contains(schema.Required, key) {
			schema.Required = append(schema.Required, key)
		}
	}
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

// mergedProp should be used when "# @schema mergeProperties" is active
func (p parsePtr) mergedProp(name string) parsePtr {
	return parsePtr{
		values: p.values.Prop(name),
		schema: p.schema.Prop("additionalProperties"),
	}
}

func (p parsePtr) item(index int) parsePtr {
	return parsePtr{
		values: p.values.Item(index),
		schema: p.schema.Prop("items"),
	}
}

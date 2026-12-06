package pkg

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"iter"
	"math/bits"
	"net/url"
	"path"
	"path/filepath"
	"strings"

	"github.com/losisin/helm-values-schema-json/v3/internal/omap"
	"github.com/losisin/helm-values-schema-json/v3/internal/yamlutil"
	"go.yaml.in/yaml/v3"
)

// SchemaKind is an internal enum used to be able to parse
// an entire schema as a boolean, which is used on fields like
// "additionalProperties".
//
// The zero value is "treat this as an object".
type SchemaKind byte

const (
	SchemaKindObject SchemaKind = iota
	SchemaKindTrue
	SchemaKindFalse
)

// SchemaTrue returns a newly allocated schema that just evaluates to "true"
// when encoded as JSON/YAML.
func SchemaTrue() *Schema { return &Schema{kind: SchemaKindTrue} }

// SchemaTrue returns a newly allocated schema that just evaluates to "false"
// when encoded as JSON/YAML.
func SchemaFalse() *Schema { return &Schema{kind: SchemaKindFalse} }

func SchemaBool(value bool) *Schema {
	if value {
		return SchemaTrue()
	}
	return SchemaFalse()
}

// IsBool returns true when the [Schema] represents a boolean value
// instead of an object.
func (k SchemaKind) IsBool() bool {
	switch k {
	case SchemaKindTrue, SchemaKindFalse:
		return true
	default:
		return false
	}
}

// String implements [fmt.Stringer].
func (k SchemaKind) String() string {
	switch k {
	case SchemaKindTrue:
		return "true"
	case SchemaKindFalse:
		return "false"
	case SchemaKindObject:
		return "object"
	default:
		return fmt.Sprintf("SchemaKind(%d)", k)
	}
}

// GoString implements [fmt.GoStringer],
// and is used in debug output such as:
//
//	fmt.Sprint("%#v", kind)
func (k SchemaKind) GoString() string {
	return k.String()
}

type Schema struct {
	kind SchemaKind

	// Field ordering is taken from https://github.com/sourcemeta/core/blob/429eb970f3e303c3f61ba3cf066c7bd766453e15/src/core/jsonschema/jsonschema.cc#L459-L546
	Schema                string                      `json:"$schema,omitempty" yaml:"$schema,omitempty"`
	ID                    string                      `json:"$id,omitempty" yaml:"$id,omitempty"`
	Vocabulary            *omap.Map[string, bool]     `json:"$vocabulary,omitempty" yaml:"$vocabulary,omitempty"`
	Anchor                string                      `json:"$anchor,omitempty" yaml:"$anchor,omitempty"`
	DynamicAnchor         string                      `json:"$dynamicAnchor,omitempty" yaml:"$dynamicAnchor,omitempty"`
	RecursiveAnchor       string                      `json:"$recursiveAnchor,omitempty" yaml:"$recursiveAnchor,omitempty"` // Deprecated. Replaced by $dynamicAnchor
	Title                 string                      `json:"title,omitempty" yaml:"title,omitempty"`
	Description           string                      `json:"description,omitempty" yaml:"description,omitempty"`
	MarkdownDescription   string                      `json:"markdownDescription,omitempty" yaml:"markdownDescription,omitempty"`
	Comment               string                      `json:"$comment,omitempty" yaml:"$comment,omitempty"`
	Examples              []any                       `json:"examples,omitempty" yaml:"examples,omitempty"`
	Deprecated            bool                        `json:"deprecated,omitzero" yaml:"deprecated,omitempty"`
	DeprecationMessage    string                      `json:"deprecationMessage,omitempty" yaml:"deprecationMessage,omitempty"`
	ReadOnly              bool                        `json:"readOnly,omitzero" yaml:"readOnly,omitempty"`
	WriteOnly             bool                        `json:"writeOnly,omitzero" yaml:"writeOnly,omitempty"`
	Default               any                         `json:"default,omitzero" yaml:"default,omitempty"`
	Ref                   string                      `json:"$ref,omitempty" yaml:"$ref,omitempty"`
	RefReferrer           Referrer                    `json:"-" yaml:"-"`
	DynamicRef            string                      `json:"$dynamicRef,omitempty" yaml:"$dynamicRef,omitempty"`
	DynamicRefReferrer    Referrer                    `json:"-" yaml:"-"`
	RecursiveRef          string                      `json:"$recursiveRef,omitempty" yaml:"$recursiveRef,omitempty"` // Deprecated. Replaced by $dynamicRef
	Type                  Type                        `json:"type,omitzero" yaml:"type,omitempty"`
	Const                 any                         `json:"const,omitzero" yaml:"const,omitempty"`
	Enum                  []any                       `json:"enum,omitempty" yaml:"enum,omitempty"`
	AllOf                 []*Schema                   `json:"allOf,omitempty" yaml:"allOf,omitempty"`
	AnyOf                 []*Schema                   `json:"anyOf,omitempty" yaml:"anyOf,omitempty"`
	OneOf                 []*Schema                   `json:"oneOf,omitempty" yaml:"oneOf,omitempty"`
	Not                   *Schema                     `json:"not,omitempty" yaml:"not,omitempty"`
	If                    *Schema                     `json:"if,omitempty" yaml:"if,omitempty"`
	Then                  *Schema                     `json:"then,omitempty" yaml:"then,omitempty"`
	Else                  *Schema                     `json:"else,omitempty" yaml:"else,omitempty"`
	ExclusiveMaximum      *float64                    `json:"exclusiveMaximum,omitempty" yaml:"exclusiveMaximum,omitempty"`
	Maximum               *float64                    `json:"maximum,omitempty" yaml:"maximum,omitempty"`
	ExclusiveMinimum      *float64                    `json:"exclusiveMinimum,omitempty" yaml:"exclusiveMinimum,omitempty"`
	Minimum               *float64                    `json:"minimum,omitempty" yaml:"minimum,omitempty"`
	MultipleOf            *float64                    `json:"multipleOf,omitempty" yaml:"multipleOf,omitempty"`
	Pattern               string                      `json:"pattern,omitempty" yaml:"pattern,omitempty"`
	Format                string                      `json:"format,omitempty" yaml:"format,omitempty"`
	MaxLength             *uint64                     `json:"maxLength,omitempty" yaml:"maxLength,omitempty"`
	MinLength             *uint64                     `json:"minLength,omitempty" yaml:"minLength,omitempty"`
	ContentEncoding       string                      `json:"contentEncoding,omitempty" yaml:"contentEncoding,omitempty"`
	ContentMediaType      string                      `json:"contentMediaType,omitempty" yaml:"contentMediaType,omitempty"`
	ContentSchema         *Schema                     `json:"contentSchema,omitempty" yaml:"contentSchema,omitempty"`
	MaxItems              *uint64                     `json:"maxItems,omitempty" yaml:"maxItems,omitempty"`
	MinItems              *uint64                     `json:"minItems,omitempty" yaml:"minItems,omitempty"`
	UniqueItems           bool                        `json:"uniqueItems,omitzero" yaml:"uniqueItems,omitempty"`
	MaxContains           *uint64                     `json:"maxContains,omitempty" yaml:"maxContains,omitempty"`
	MinContains           *uint64                     `json:"minContains,omitempty" yaml:"minContains,omitempty"`
	Contains              *Schema                     `json:"contains,omitempty" yaml:"contains,omitempty"`
	PrefixItems           []*Schema                   `json:"prefixItems,omitempty" yaml:"prefixItems,omitempty"`
	Items                 *Schema                     `json:"items,omitempty" yaml:"items,omitempty"`
	AdditionalItems       *Schema                     `json:"additionalItems,omitempty" yaml:"additionalItems,omitempty"`
	UnevaluatedItems      *Schema                     `json:"unevaluatedItems,omitempty" yaml:"unevaluatedItems,omitempty"`
	Required              []string                    `json:"required,omitempty" yaml:"required,omitempty"`
	MaxProperties         *uint64                     `json:"maxProperties,omitempty" yaml:"maxProperties,omitempty"`
	MinProperties         *uint64                     `json:"minProperties,omitempty" yaml:"minProperties,omitempty"`
	PropertyNames         *Schema                     `json:"propertyNames,omitempty" yaml:"propertyNames,omitempty"`
	Properties            *omap.Map[string, *Schema]  `json:"properties,omitempty" yaml:"properties,omitempty"`
	PatternProperties     *omap.Map[string, *Schema]  `json:"patternProperties,omitempty" yaml:"patternProperties,omitempty"`
	AdditionalProperties  *Schema                     `json:"additionalProperties,omitempty" yaml:"additionalProperties,omitempty"`
	UnevaluatedProperties *Schema                     `json:"unevaluatedProperties,omitempty" yaml:"unevaluatedProperties,omitempty"`
	DependentRequired     *omap.Map[string, []string] `json:"dependentRequired,omitempty" yaml:"dependentRequired,omitempty"`
	Dependencies          any                         `json:"dependencies,omitzero" yaml:"dependencies,omitempty"` // Deprecated. Replaced by "dependentSchemas" and "dependentRequired"
	DependentSchemas      *omap.Map[string, *Schema]  `json:"dependentSchemas,omitempty" yaml:"dependentSchemas,omitempty"`

	Defs *omap.Map[string, *Schema] `json:"$defs,omitempty" yaml:"$defs,omitempty"`
	// Deprecated: This field was renamed to "$defs" in draft 2019-09,
	// but the field is kept in this struct to allow bundled schemas to use them.
	Definitions *omap.Map[string, *Schema] `json:"definitions,omitempty" yaml:"definitions,omitempty"`

	SkipProperties   bool  `json:"-" yaml:"-"`
	MergeProperties  bool  `json:"-" yaml:"-"`
	Hidden           bool  `json:"-" yaml:"-"`
	RequiredByParent bool  `json:"-" yaml:"-"`
	Nullable         *bool `json:"-" yaml:"-"`
	// HasNonNullValue is set when the schema comes from a non-null value in a values file,
	// meaning Helm deletes the key when a user sets it to null.
	HasNonNullValue bool `json:"-" yaml:"-"`
}

func (s *Schema) IsZero() bool {
	if s == nil {
		return true
	}
	switch {
	case s.kind != 0,
		len(s.Schema) > 0,
		len(s.ID) > 0,
		!s.Vocabulary.IsZero(),
		len(s.Anchor) > 0,
		len(s.DynamicAnchor) > 0,
		len(s.RecursiveAnchor) > 0,
		len(s.Title) > 0,
		len(s.Description) > 0,
		len(s.MarkdownDescription) > 0,
		len(s.Comment) > 0,
		len(s.Examples) > 0,
		s.Deprecated,
		len(s.DeprecationMessage) > 0,
		s.ReadOnly,
		s.WriteOnly,
		s.Default != nil,
		len(s.Ref) > 0,
		len(s.DynamicRef) > 0,
		len(s.RecursiveRef) > 0,
		s.Type != TypeUnset,
		s.Const != nil,
		len(s.Enum) > 0,
		len(s.AllOf) > 0,
		len(s.AnyOf) > 0,
		len(s.OneOf) > 0,
		s.Not != nil,
		s.If != nil,
		s.Then != nil,
		s.Else != nil,
		s.ExclusiveMaximum != nil,
		s.Maximum != nil,
		s.ExclusiveMinimum != nil,
		s.Minimum != nil,
		s.MultipleOf != nil,
		len(s.Pattern) > 0,
		len(s.Format) > 0,
		s.MaxLength != nil,
		s.MinLength != nil,
		len(s.ContentEncoding) > 0,
		len(s.ContentMediaType) > 0,
		s.ContentSchema != nil,
		s.MaxItems != nil,
		s.MinItems != nil,
		s.UniqueItems,
		s.MaxContains != nil,
		s.MinContains != nil,
		s.Contains != nil,
		len(s.PrefixItems) > 0,
		s.Items != nil,
		s.AdditionalItems != nil,
		s.UnevaluatedItems != nil,
		len(s.Required) > 0,
		s.MaxProperties != nil,
		s.MinProperties != nil,
		s.PropertyNames != nil,
		!s.Properties.IsZero(),
		!s.PatternProperties.IsZero(),
		s.AdditionalProperties != nil,
		s.UnevaluatedProperties != nil,
		!s.Defs.IsZero(),
		!s.Definitions.IsZero(),
		!s.DependentRequired.IsZero(),
		s.Dependencies != nil,
		!s.DependentSchemas.IsZero():
		return false
	default:
		return true
	}
}

var (
	_ json.UnmarshalerFrom = &Schema{}
	_ json.MarshalerTo     = &Schema{}
	_ yaml.Unmarshaler     = &Schema{}
	_ yaml.Marshaler       = &Schema{}
)

// UnmarshalJSONFrom implements [json.UnmarshalerFrom].
func (s *Schema) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	switch dec.PeekKind() {
	case jsontext.KindTrue:
		s.SetKind(SchemaKindTrue)
		_, err := dec.ReadValue()
		return err
	case jsontext.KindFalse:
		s.SetKind(SchemaKindFalse)
		_, err := dec.ReadValue()
		return err
	default:
		// Unmarshal using a new type to not cause infinite recursion when unmarshalling
		type schema Schema
		model := (*schema)(s)
		return json.UnmarshalDecode(dec, model)
	}
}

// MarshalJSONTo implements [json.MarshalerTo].
func (s *Schema) MarshalJSONTo(enc *jsontext.Encoder) error {
	switch s.Kind() {
	case SchemaKindTrue:
		return enc.WriteToken(jsontext.True)
	case SchemaKindFalse:
		return enc.WriteToken(jsontext.False)
	default:
		type schema Schema
		return json.MarshalEncode(enc, (*schema)(s))
	}
}

// UnmarshalYAML implements [yaml.Unmarshaler].
func (s *Schema) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.ScalarNode && value.ShortTag() == "!!bool" {
		var b bool
		if err := value.Decode(&b); err != nil {
			return err
		}
		if b {
			s.SetKind(SchemaKindTrue)
		} else {
			s.SetKind(SchemaKindFalse)
		}
		return nil
	}

	// Unmarshal using a new type to not cause infinite recursion when unmarshalling
	type schema Schema
	model := (*schema)(s)
	return value.Decode(model)
}

// MarshalYAML implements [yaml.Marshaler].
func (s *Schema) MarshalYAML() (any, error) {
	switch s.Kind() {
	case SchemaKindTrue:
		return true, nil
	case SchemaKindFalse:
		return false, nil
	default:
		type schema Schema
		return (*schema)(s), nil
	}
}

func (s *Schema) Kind() SchemaKind {
	if s == nil {
		return SchemaKindObject
	}
	return s.kind
}

func (s *Schema) SetKind(kind SchemaKind) {
	if s == nil {
		panic(fmt.Errorf("Schema.SetKind(%#v): method receiver must not be nil", kind))
	}
	switch kind {
	case SchemaKindTrue:
		*s = Schema{kind: SchemaKindTrue} // will implicitly reset all other fields to zero
	case SchemaKindFalse:
		*s = Schema{kind: SchemaKindFalse} // will implicitly reset all other fields to zero
	case SchemaKindObject:
		s.kind = SchemaKindObject
	default:
		panic(fmt.Errorf("Schema.SetKind(%#v): unexpected kind", kind))
	}
}

func getSchemaURL(draft int) (string, error) {
	switch draft {
	case 4:
		return "http://json-schema.org/draft-04/schema#", nil
	case 6:
		return "http://json-schema.org/draft-06/schema#", nil
	case 7:
		return "http://json-schema.org/draft-07/schema#", nil
	case 2019:
		return "https://json-schema.org/draft/2019-09/schema", nil
	case 2020:
		return "https://json-schema.org/draft/2020-12/schema", nil
	default:
		return "", errors.New("invalid draft version. Please use one of: 4, 6, 7, 2019, 2020")
	}
}

func parseNode(ptr Ptr, keyNode, valNode *yaml.Node, useHelmDocs bool) (*Schema, error) {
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
			childSchema, err := parseNode(ptr.Prop(childKeyNode.Value), childKeyNode, childValNode, useHelmDocs)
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
			itemSchema, err := parseNode(ptr.Item(i), nil, itemNode, useHelmDocs)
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

	schemaComments, helmDocsComments := getComments(keyNode, valNode, useHelmDocs)

	if useHelmDocs {
		helmDocs, err := ParseHelmDocsComment(helmDocsComments)
		if err != nil {
			return nil, fmt.Errorf("%s: parse helm-docs comment: %w", ptr, err)
		}
		if len(helmDocs.Path) == 0 || ptr.Equals(Ptr(helmDocs.Path)) {
			schema.Description = helmDocs.Description
		}
	}

	if err := processComment(schema, schemaComments, valNode); err != nil {
		return nil, fmt.Errorf("%s: parse @schema comments: %w", ptr, err)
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

// Subschemas iterates through all [Schema] fields on schema.
// It does not recurse.
//
// This method *is* an [iter.Seq2] instead of returning one,
// to avoid excess heap allocations of the method closure
func (schema *Schema) Subschemas(yield func(SmallPtr, *Schema) bool) {
	for index, subSchema := range schema.AllOf {
		if subSchema.Kind() == SchemaKindObject && !yield(NewSmallPtrItem("allOf", index), subSchema) {
			return
		}
	}
	for index, subSchema := range schema.AnyOf {
		if subSchema.Kind() == SchemaKindObject && !yield(NewSmallPtrItem("anyOf", index), subSchema) {
			return
		}
	}
	for index, subSchema := range schema.OneOf {
		if subSchema.Kind() == SchemaKindObject && !yield(NewSmallPtrItem("oneOf", index), subSchema) {
			return
		}
	}
	if schema.Not != nil {
		if schema.Not.Kind() == SchemaKindObject && !yield(NewSmallPtr("not"), schema.Not) {
			return
		}
	}
	if schema.If != nil {
		if schema.If.Kind() == SchemaKindObject && !yield(NewSmallPtr("if"), schema.If) {
			return
		}
	}
	if schema.Then != nil {
		if schema.Then.Kind() == SchemaKindObject && !yield(NewSmallPtr("then"), schema.Then) {
			return
		}
	}
	if schema.Else != nil {
		if schema.Else.Kind() == SchemaKindObject && !yield(NewSmallPtr("else"), schema.Else) {
			return
		}
	}
	if schema.ContentSchema != nil {
		if schema.ContentSchema.Kind() == SchemaKindObject && !yield(NewSmallPtr("contentSchema"), schema.ContentSchema) {
			return
		}
	}
	if schema.Contains != nil {
		if schema.Contains.Kind() == SchemaKindObject && !yield(NewSmallPtr("contains"), schema.Contains) {
			return
		}
	}
	for index, subSchema := range schema.PrefixItems {
		if subSchema.Kind() == SchemaKindObject && !yield(NewSmallPtrItem("prefixItems", index), subSchema) {
			return
		}
	}
	if schema.Items != nil {
		if schema.Items.Kind() == SchemaKindObject && !yield(NewSmallPtr("items"), schema.Items) {
			return
		}
	}
	if schema.AdditionalItems != nil {
		if schema.AdditionalItems.Kind() == SchemaKindObject && !yield(NewSmallPtr("additionalItems"), schema.AdditionalItems) {
			return
		}
	}
	if schema.UnevaluatedItems != nil {
		if schema.UnevaluatedItems.Kind() == SchemaKindObject && !yield(NewSmallPtr("unevaluatedItems"), schema.UnevaluatedItems) {
			return
		}
	}
	if schema.PropertyNames != nil {
		if schema.PropertyNames.Kind() == SchemaKindObject && !yield(NewSmallPtr("propertyNames"), schema.PropertyNames) {
			return
		}
	}
	for key, subSchema := range schema.Properties.All() {
		if subSchema.Kind() == SchemaKindObject && !yield(NewSmallPtrProp("properties", key), subSchema) {
			return
		}
	}
	for key, subSchema := range schema.PatternProperties.All() {
		if subSchema.Kind() == SchemaKindObject && !yield(NewSmallPtrProp("patternProperties", key), subSchema) {
			return
		}
	}
	if schema.AdditionalProperties != nil {
		if schema.AdditionalProperties.Kind() == SchemaKindObject && !yield(NewSmallPtr("additionalProperties"), schema.AdditionalProperties) {
			return
		}
	}
	if schema.UnevaluatedProperties != nil {
		if schema.UnevaluatedProperties.Kind() == SchemaKindObject && !yield(NewSmallPtr("unevaluatedProperties"), schema.UnevaluatedProperties) {
			return
		}
	}
	for key, subSchema := range schema.DependentSchemas.All() {
		if subSchema.Kind() == SchemaKindObject && !yield(NewSmallPtrProp("dependentSchemas", key), subSchema) {
			return
		}
	}
	for key, subSchema := range schema.Defs.All() {
		if subSchema.Kind() == SchemaKindObject && !yield(NewSmallPtrProp("$defs", key), subSchema) {
			return
		}
	}
	for key, subSchema := range schema.Definitions.All() {
		if subSchema.Kind() == SchemaKindObject && !yield(NewSmallPtrProp("definitions", key), subSchema) {
			return
		}
	}
}

func (s *Schema) ParseRef() (*url.URL, error) {
	if s == nil || s.Ref == "" {
		return nil, nil
	}
	ref, err := url.Parse(s.Ref)
	if err != nil {
		return nil, err
	}
	if s.RefReferrer.IsZero() {
		return ref, nil
	}
	if ref.Scheme != "" && ref.Scheme != "file" {
		// Only have custom logic when $ref is a local file
		return ref, nil
	}
	refFile, err := ParseRefFileURL(ref)
	if err != nil {
		return nil, err
	}
	return s.RefReferrer.Join(refFile), nil
}

func (s *Schema) SetReferrer(ref Referrer) {
	if s == nil {
		return
	}
	for _, sub := range s.Subschemas {
		sub.SetReferrer(ref)
	}
	if s.Ref != "" {
		s.RefReferrer = ref
	}
	if s.DynamicRef != "" {
		s.DynamicRefReferrer = ref
	}
}

// Referrer holds information about what is referencing a schema.
// This is used when resolving $ref to load the appropriate files or URLs.
// Only one of "File" or "URL" should to be set at a time.
type Referrer struct {
	dir string
	url *url.URL
}

// ReferrerDir returns a [Referrer] using an path to a directory.
func ReferrerDir(dir string) Referrer {
	return Referrer{dir: dir}
}

// ReferrerURL returns a [Referrer] using a URL.
func ReferrerURL(url *url.URL) Referrer {
	// Clone it just to make sure we don't get any weird memory reuse bugs
	clone := *url
	return Referrer{url: &clone}
}

// IsZero returns true when neither File nor URL has been set.
func (r Referrer) IsZero() bool {
	return r == (Referrer{})
}

func (r Referrer) Join(refFile RefFile) *url.URL {
	if r.url != nil {
		urlClone := *r.url
		urlClone.Path = path.Join(urlClone.Path, refFile.Path)
		urlClone.Fragment = refFile.Frag
		return &urlClone
	}

	return &url.URL{
		Path:     path.Join(filepath.ToSlash(r.dir), refFile.Path),
		Fragment: refFile.Frag,
	}
}

// RefFile is a parsed "$ref: file://" schema property
type RefFile struct {
	Path string
	Frag string
}

func (r RefFile) String() string {
	if r.Frag != "" {
		return fmt.Sprintf("%s#%s", r.Path, r.Frag)
	}
	return r.Path
}

func ParseRefFile(ref string) (RefFile, error) {
	if ref == "" {
		return RefFile{}, nil
	}
	if after, ok := strings.CutPrefix(ref, "#"); ok {
		return RefFile{Frag: after}, nil
	}
	u, err := url.Parse(ref)
	if err != nil {
		return RefFile{}, err
	}
	return ParseRefFileURL(u)
}

func ParseRefFileURL(u *url.URL) (RefFile, error) {
	refFile, err := ParseRefFileURLAllowAbs(u)

	if strings.HasPrefix(refFile.Path, "/") {
		// Treat "/foo" & "file:///" as invalid
		return RefFile{}, fmt.Errorf("absolute paths not supported")
	}

	return refFile, err
}

func ParseRefFileURLAllowAbs(u *url.URL) (RefFile, error) {
	switch {
	case u.Scheme != "" && u.Scheme != "file":
		return RefFile{}, nil

	case u.RawQuery != "":
		return RefFile{}, fmt.Errorf("file query parameters not supported")

	case u.User != nil:
		return RefFile{}, fmt.Errorf("file URL user info not supported")

	case u.Scheme == "file" && u.Host == "" && u.Path == "":
		return RefFile{}, fmt.Errorf("unexpected empty file://")
	}

	clone := *u
	if clone.Host != "" {
		clone.Path = path.Join(u.Host, u.Path)
		clone.Host = ""
	}

	return RefFile{
		Path: clone.Path,
		Frag: clone.Fragment,
	}, nil
}

// Type is a JSON schema 'type' field.
type Type uint8

const (
	TypeUnset Type = (1 << iota) >> 1

	TypeArray
	TypeBoolean
	TypeInteger
	TypeNull
	TypeNumber
	TypeObject
	TypeString

	TypeAny = TypeArray | TypeBoolean | TypeInteger | TypeNull | TypeNumber | TypeObject | TypeString
)

var ErrInvalidType = errors.New("invalid type, must be one of: array, boolean, integer, null, number, object, string")

var (
	_ json.MarshalerTo     = Type(0)
	_ json.UnmarshalerFrom = new(Type)
	_ yaml.Marshaler       = Type(0)
	_ yaml.Unmarshaler     = new(Type)
)

func ParseType(t string) (Type, error) {
	switch t {
	case "array":
		return TypeArray, nil
	case "boolean":
		return TypeBoolean, nil
	case "integer":
		return TypeInteger, nil
	case "null":
		return TypeNull, nil
	case "number":
		return TypeNumber, nil
	case "object":
		return TypeObject, nil
	case "string":
		return TypeString, nil
	default:
		return 0, ErrInvalidType
	}
}

func (t Type) IsArray() bool   { return t&TypeArray != 0 }
func (t Type) IsBoolean() bool { return t&TypeBoolean != 0 }
func (t Type) IsInteger() bool { return t&TypeInteger != 0 }
func (t Type) IsNull() bool    { return t&TypeNull != 0 }
func (t Type) IsNumber() bool  { return t&TypeNumber != 0 }
func (t Type) IsObject() bool  { return t&TypeObject != 0 }
func (t Type) IsString() bool  { return t&TypeString != 0 }

func (t Type) Contains(typ Type) bool { return t&typ != 0 }

func (t *Type) Add(typ Type) bool {
	if t.Contains(typ) {
		return false
	}
	*t = t.With(typ)
	return true
}

func (t *Type) Delete(typ Type) bool {
	if !t.Contains(typ) {
		return false
	}
	*t = t.Without(typ)
	return true
}

func (t Type) With(typ Type) Type    { return t | typ }
func (t Type) Without(typ Type) Type { return t & (^typ) }

func (t Type) Len() int {
	return bits.OnesCount8(uint8(t))
}

func (t Type) Strings() iter.Seq[string] {
	return func(yield func(string) bool) {
		types := []Type{TypeArray, TypeBoolean, TypeInteger, TypeNumber, TypeObject, TypeString, TypeNull}
		for _, typ := range types {
			if t.Contains(typ) && !yield(typ.singletonString()) {
				return
			}
		}
	}
}

func (t Type) singletonString() string {
	switch t {
	case TypeUnset:
		return ""
	case TypeArray:
		return "array"
	case TypeBoolean:
		return "boolean"
	case TypeInteger:
		return "integer"
	case TypeNull:
		return "null"
	case TypeNumber:
		return "number"
	case TypeObject:
		return "object"
	case TypeString:
		return "string"
	default:
		return "unknown"
	}
}

// MarshalJSONTo implements [json.MarshalerTo].
func (t Type) MarshalJSONTo(enc *jsontext.Encoder) error {
	switch t.Len() {
	case 0:
		return enc.WriteToken(jsontext.Null)
	case 1:
		return enc.WriteToken(jsontext.String(t.singletonString()))
	default:
		_ = enc.WriteToken(jsontext.BeginArray) // realistically never fails, and we'll catch errors on next WriteToken
		for s := range t.Strings() {
			if err := enc.WriteToken(jsontext.String(s)); err != nil {
				return err
			}
		}
		return enc.WriteToken(jsontext.EndArray)
	}
}

// UnmarshalJSONFrom implements [json.UnmarshalerFrom].
func (t *Type) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	tok, _ := dec.ReadToken() // can't error, as first token has already been peeked
	switch tok.Kind() {
	case jsontext.KindNull:
		*t = TypeUnset
		return nil
	case jsontext.KindString:
		parsed, err := ParseType(tok.String())
		if err != nil {
			return err
		}
		*t = parsed
		return nil
	case jsontext.KindBeginArray:
		// let's continue
	case jsontext.KindBeginObject:
		// custom error message, instead of "unexpected JSON {"
		return fmt.Errorf("unexpected JSON object")
	default:
		return fmt.Errorf("unexpected JSON %s", tok.Kind())
	}
	*t = TypeUnset
	for {
		if dec.PeekKind() == jsontext.KindEndArray {
			_, err := dec.ReadToken()
			return err
		}
		var typ string
		if err := json.UnmarshalDecode(dec, &typ); err != nil {
			return err
		}
		parsed, err := ParseType(typ)
		if err != nil {
			return err
		}
		t.Add(parsed)
	}
}

// MarshalYAML implements [yaml.Marshaler].
func (t Type) MarshalYAML() (any, error) {
	switch t.Len() {
	case 0:
		return nil, nil
	case 1:
		return yamlutil.String(t.singletonString()), nil
	default:
		nodes := make([]*yaml.Node, 0, t.Len())
		for s := range t.Strings() {
			nodes = append(nodes, yamlutil.String(s))
		}
		seq := yamlutil.Seq(nodes...)
		seq.Style = yaml.FlowStyle
		return seq, nil
	}
}

// UnmarshalYAML implements [yaml.Unmarshaler].
func (t *Type) UnmarshalYAML(value *yaml.Node) error {
	switch value.Kind {
	case yaml.ScalarNode:
		var typ string
		if err := value.Decode(&typ); err != nil {
			return err
		}
		parsed, err := ParseType(typ)
		if err != nil {
			return err
		}
		*t = parsed
		return nil
	}
	var types []string
	if err := value.Decode(&types); err != nil {
		return err
	}
	var result Type
	for _, typ := range types {
		parsed, err := ParseType(typ)
		if err != nil {
			return err
		}
		result |= parsed
	}
	*t = result
	return nil
}

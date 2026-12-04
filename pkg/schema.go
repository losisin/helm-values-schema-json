package pkg

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"strings"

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
	Schema                string              `json:"$schema,omitempty" yaml:"$schema,omitempty"`
	ID                    string              `json:"$id,omitempty" yaml:"$id,omitempty"`
	Vocabulary            map[string]bool     `json:"$vocabulary,omitempty" yaml:"$vocabulary,omitempty"`
	Anchor                string              `json:"$anchor,omitempty" yaml:"$anchor,omitempty"`
	DynamicAnchor         string              `json:"$dynamicAnchor,omitempty" yaml:"$dynamicAnchor,omitempty"`
	RecursiveAnchor       string              `json:"$recursiveAnchor,omitempty" yaml:"$recursiveAnchor,omitempty"` // Deprecated. Replaced by $dynamicAnchor
	Title                 string              `json:"title,omitempty" yaml:"title,omitempty"`
	Description           string              `json:"description,omitempty" yaml:"description,omitempty"`
	Comment               string              `json:"$comment,omitempty" yaml:"$comment,omitempty"`
	Examples              []any               `json:"examples,omitempty" yaml:"examples,omitempty"`
	Deprecated            bool                `json:"deprecated,omitempty" yaml:"deprecated,omitempty"`
	ReadOnly              bool                `json:"readOnly,omitempty" yaml:"readOnly,omitempty"`
	WriteOnly             bool                `json:"writeOnly,omitempty" yaml:"writeOnly,omitempty"`
	Default               any                 `json:"default,omitempty" yaml:"default,omitempty"`
	Ref                   string              `json:"$ref,omitempty" yaml:"$ref,omitempty"`
	RefReferrer           Referrer            `json:"-" yaml:"-"`
	DynamicRef            string              `json:"$dynamicRef,omitempty" yaml:"$dynamicRef,omitempty"`
	DynamicRefReferrer    Referrer            `json:"-" yaml:"-"`
	RecursiveRef          string              `json:"$recursiveRef,omitempty" yaml:"$recursiveRef,omitempty"` // Deprecated. Replaced by $dynamicRef
	Type                  any                 `json:"type,omitempty" yaml:"type,omitempty"`
	Const                 any                 `json:"const,omitempty" yaml:"const,omitempty"`
	Enum                  []any               `json:"enum,omitempty" yaml:"enum,omitempty"`
	AllOf                 []*Schema           `json:"allOf,omitempty" yaml:"allOf,omitempty"`
	AnyOf                 []*Schema           `json:"anyOf,omitempty" yaml:"anyOf,omitempty"`
	OneOf                 []*Schema           `json:"oneOf,omitempty" yaml:"oneOf,omitempty"`
	Not                   *Schema             `json:"not,omitempty" yaml:"not,omitempty"`
	If                    *Schema             `json:"if,omitempty" yaml:"if,omitempty"`
	Then                  *Schema             `json:"then,omitempty" yaml:"then,omitempty"`
	Else                  *Schema             `json:"else,omitempty" yaml:"else,omitempty"`
	ExclusiveMaximum      *float64            `json:"exclusiveMaximum,omitempty" yaml:"exclusiveMaximum,omitempty"`
	Maximum               *float64            `json:"maximum,omitempty" yaml:"maximum,omitempty"`
	ExclusiveMinimum      *float64            `json:"exclusiveMinimum,omitempty" yaml:"exclusiveMinimum,omitempty"`
	Minimum               *float64            `json:"minimum,omitempty" yaml:"minimum,omitempty"`
	MultipleOf            *float64            `json:"multipleOf,omitempty" yaml:"multipleOf,omitempty"`
	Pattern               string              `json:"pattern,omitempty" yaml:"pattern,omitempty"`
	Format                string              `json:"format,omitempty" yaml:"format,omitempty"`
	MaxLength             *uint64             `json:"maxLength,omitempty" yaml:"maxLength,omitempty"`
	MinLength             *uint64             `json:"minLength,omitempty" yaml:"minLength,omitempty"`
	ContentEncoding       string              `json:"contentEncoding,omitempty" yaml:"contentEncoding,omitempty"`
	ContentMediaType      string              `json:"contentMediaType,omitempty" yaml:"contentMediaType,omitempty"`
	ContentSchema         *Schema             `json:"contentSchema,omitempty" yaml:"contentSchema,omitempty"`
	MaxItems              *uint64             `json:"maxItems,omitempty" yaml:"maxItems,omitempty"`
	MinItems              *uint64             `json:"minItems,omitempty" yaml:"minItems,omitempty"`
	UniqueItems           bool                `json:"uniqueItems,omitempty" yaml:"uniqueItems,omitempty"`
	MaxContains           *uint64             `json:"maxContains,omitempty" yaml:"maxContains,omitempty"`
	MinContains           *uint64             `json:"minContains,omitempty" yaml:"minContains,omitempty"`
	Contains              *Schema             `json:"contains,omitempty" yaml:"contains,omitempty"`
	PrefixItems           []*Schema           `json:"prefixItems,omitempty" yaml:"prefixItems,omitempty"`
	Items                 *Schema             `json:"items,omitempty" yaml:"items,omitempty"`
	AdditionalItems       *Schema             `json:"additionalItems,omitempty" yaml:"additionalItems,omitempty"`
	UnevaluatedItems      *Schema             `json:"unevaluatedItems,omitempty" yaml:"unevaluatedItems,omitempty"`
	Required              []string            `json:"required,omitempty" yaml:"required,omitempty"`
	MaxProperties         *uint64             `json:"maxProperties,omitempty" yaml:"maxProperties,omitempty"`
	MinProperties         *uint64             `json:"minProperties,omitempty" yaml:"minProperties,omitempty"`
	PropertyNames         *Schema             `json:"propertyNames,omitempty" yaml:"propertyNames,omitempty"`
	Properties            map[string]*Schema  `json:"properties,omitempty" yaml:"properties,omitempty"`
	PatternProperties     map[string]*Schema  `json:"patternProperties,omitempty" yaml:"patternProperties,omitempty"`
	AdditionalProperties  *Schema             `json:"additionalProperties,omitempty" yaml:"additionalProperties,omitempty"`
	UnevaluatedProperties *Schema             `json:"unevaluatedProperties,omitempty" yaml:"unevaluatedProperties,omitempty"`
	DependentRequired     map[string][]string `json:"dependentRequired,omitempty" yaml:"dependentRequired,omitempty"`
	Dependencies          any                 `json:"dependencies,omitempty" yaml:"dependencies,omitempty"` // Deprecated. Replaced by "dependentSchemas" and "dependentRequired"
	DependentSchemas      map[string]*Schema  `json:"dependentSchemas,omitempty" yaml:"dependentSchemas,omitempty"`

	Defs map[string]*Schema `json:"$defs,omitempty" yaml:"$defs,omitempty"`
	// Deprecated: This field was renamed to "$defs" in draft 2019-09,
	// but the field is kept in this struct to allow bundled schemas to use them.
	Definitions map[string]*Schema `json:"definitions,omitempty" yaml:"definitions,omitempty"`

	SkipProperties   bool `json:"-" yaml:"-"`
	MergeProperties  bool `json:"-" yaml:"-"`
	Hidden           bool `json:"-" yaml:"-"`
	RequiredByParent bool `json:"-" yaml:"-"`
}

func (s *Schema) IsZero() bool {
	if s == nil {
		return true
	}
	switch {
	case s.kind != 0,
		len(s.Schema) > 0,
		len(s.ID) > 0,
		len(s.Vocabulary) > 0,
		len(s.Anchor) > 0,
		len(s.DynamicAnchor) > 0,
		len(s.RecursiveAnchor) > 0,
		len(s.Title) > 0,
		len(s.Description) > 0,
		len(s.Comment) > 0,
		len(s.Examples) > 0,
		s.Deprecated,
		s.ReadOnly,
		s.WriteOnly,
		s.Default != nil,
		len(s.Ref) > 0,
		len(s.DynamicRef) > 0,
		len(s.RecursiveRef) > 0,
		s.Type != nil,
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
		len(s.Properties) > 0,
		len(s.PatternProperties) > 0,
		s.AdditionalProperties != nil,
		s.UnevaluatedProperties != nil,
		len(s.Defs) > 0,
		len(s.Definitions) > 0,
		len(s.DependentRequired) > 0,
		s.Dependencies != nil,
		len(s.DependentSchemas) > 0:
		return false
	default:
		return true
	}
}

var (
	_ json.Unmarshaler = &Schema{}
	_ json.Marshaler   = &Schema{}
	_ yaml.Unmarshaler = &Schema{}
	_ yaml.Marshaler   = &Schema{}
)

// UnmarshalJSON implements [json.Unmarshaler].
func (s *Schema) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	// checking length to not create too many intermediate strings
	if len(trimmed) <= 5 {
		switch string(trimmed) {
		case "true":
			s.SetKind(SchemaKindTrue)
			return nil
		case "false":
			s.SetKind(SchemaKindFalse)
			return nil
		}
	}

	// Unmarshal using a new type to not cause infinite recursion when unmarshalling
	type schema Schema
	model := (*schema)(s)
	return json.Unmarshal(data, model)
}

// MarshalJSON implements [json.Marshaler].
func (s *Schema) MarshalJSON() ([]byte, error) {
	switch s.Kind() {
	case SchemaKindTrue:
		return []byte("true"), nil
	case SchemaKindFalse:
		return []byte("false"), nil
	default:
		type schema Schema
		return json.Marshal((*schema)(s))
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

func (s *Schema) IsType(t string) bool {
	switch value := s.Type.(type) {
	case []any:
		for _, v := range value {
			if v == t {
				return true
			}
		}
		return false
	default:
		return value == t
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

// parseNode generates the schema of a YAML node. The parents stack holds the
// mapping and sequence nodes currently being parsed, used to detect YAML
// aliases that refer to one of their own parents.
func parseNode(ptr Ptr, keyNode, valNode *yaml.Node, useHelmDocs bool, parents []*yaml.Node) (*Schema, error) {
	schema := &Schema{}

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

	var orderedMapProperties []*Schema

	switch valNode.Kind {
	case yaml.MappingNode:
		keys := make([]string, 0, len(valNode.Content)/2)
		children := make(map[string]*Schema, len(valNode.Content)/2)
		mappingScanner := newMappingScanner(valNode, parents)
		for mappingScanner.Scan() {
			childKeyNode := mappingScanner.Key()
			childValNode := mappingScanner.Value()
			childSchema, err := parseNode(ptr.Prop(childKeyNode.Value), childKeyNode, childValNode, useHelmDocs, parents)
			if err != nil {
				return nil, err
			}

			// With merge keys the same key can be scanned more than once.
			// Keep the "@schema" annotations of the earlier ones, while the
			// last one wins on conflicts and decides if the key is hidden.
			if previous, ok := children[childKeyNode.Value]; ok {
				hidden := childSchema.Hidden
				childSchema = mergeSchemas(previous, childSchema)
				childSchema.Hidden = hidden
			} else {
				keys = append(keys, childKeyNode.Value)
			}
			children[childKeyNode.Value] = childSchema
		}
		if err := mappingScanner.Err(); err != nil {
			return nil, fmt.Errorf("%s: %w", ptr, err)
		}

		orderedMapProperties = make([]*Schema, 0, len(keys))
		properties := make(map[string]*Schema, len(keys))
		required := []string{}
		for _, key := range keys {
			childSchema := children[key]

			// Exclude hidden child schemas
			if !childSchema.Hidden {
				if childSchema.SkipProperties && childSchema.IsType("object") {
					childSchema.Properties = nil
				}
				orderedMapProperties = append(orderedMapProperties, childSchema)
				properties[key] = childSchema
				if childSchema.RequiredByParent {
					required = append(required, key)
				}
			}
		}

		schema.Type = "object"
		schema.Properties = properties

		if len(required) > 0 {
			schema.Required = required
		}

	case yaml.SequenceNode:
		schema.Type = "array"

		mergedItemSchema := &Schema{}
		hasItems := false

		for i, itemNode := range valNode.Content {
			itemSchema, err := parseNode(ptr.Item(i), nil, itemNode, useHelmDocs, parents)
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
		schema.Type = getScalarType(valNode.ShortTag())
	}

	schemaComments, helmDocsComments := getComments(keyNode, commentNode, useHelmDocs)

	if useHelmDocs {
		helmDocs, err := ParseHelmDocsComment(helmDocsComments)
		if err != nil {
			return nil, fmt.Errorf("%s: parse helm-docs comment: %w", ptr, err)
		}
		if len(helmDocs.Path) == 0 || ptr.Equals(NewPtr(helmDocs.Path...)) {
			schema.Description = helmDocs.Description
		}
	}

	if err := processComment(schema, schemaComments); err != nil {
		return nil, fmt.Errorf("%s: parse @schema comments: %w", ptr, err)
	}

	if schema.SkipProperties && schema.IsType("object") {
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

func (schema *Schema) Subschemas() iter.Seq2[Ptr, *Schema] {
	return func(yield func(Ptr, *Schema) bool) {
		for index, subSchema := range schema.AllOf {
			if subSchema.Kind() == SchemaKindObject && !yield(NewPtr("allOf").Item(index), subSchema) {
				return
			}
		}
		for index, subSchema := range schema.AnyOf {
			if subSchema.Kind() == SchemaKindObject && !yield(NewPtr("anyOf").Item(index), subSchema) {
				return
			}
		}
		for index, subSchema := range schema.OneOf {
			if subSchema.Kind() == SchemaKindObject && !yield(NewPtr("oneOf").Item(index), subSchema) {
				return
			}
		}
		if schema.Not != nil {
			if schema.Not.Kind() == SchemaKindObject && !yield(NewPtr("not"), schema.Not) {
				return
			}
		}
		if schema.If != nil {
			if schema.If.Kind() == SchemaKindObject && !yield(NewPtr("if"), schema.If) {
				return
			}
		}
		if schema.Then != nil {
			if schema.Then.Kind() == SchemaKindObject && !yield(NewPtr("then"), schema.Then) {
				return
			}
		}
		if schema.Else != nil {
			if schema.Else.Kind() == SchemaKindObject && !yield(NewPtr("else"), schema.Else) {
				return
			}
		}
		if schema.ContentSchema != nil {
			if schema.ContentSchema.Kind() == SchemaKindObject && !yield(NewPtr("contentSchema"), schema.ContentSchema) {
				return
			}
		}
		if schema.Contains != nil {
			if schema.Contains.Kind() == SchemaKindObject && !yield(NewPtr("contains"), schema.Contains) {
				return
			}
		}
		for index, subSchema := range schema.PrefixItems {
			if subSchema.Kind() == SchemaKindObject && !yield(NewPtr("prefixItems").Item(index), subSchema) {
				return
			}
		}
		if schema.Items != nil {
			if schema.Items.Kind() == SchemaKindObject && !yield(NewPtr("items"), schema.Items) {
				return
			}
		}
		if schema.AdditionalItems != nil {
			if schema.AdditionalItems.Kind() == SchemaKindObject && !yield(NewPtr("additionalItems"), schema.AdditionalItems) {
				return
			}
		}
		if schema.UnevaluatedItems != nil {
			if schema.UnevaluatedItems.Kind() == SchemaKindObject && !yield(NewPtr("unevaluatedItems"), schema.UnevaluatedItems) {
				return
			}
		}
		if schema.PropertyNames != nil {
			if schema.PropertyNames.Kind() == SchemaKindObject && !yield(NewPtr("propertyNames"), schema.PropertyNames) {
				return
			}
		}
		for key, subSchema := range iterMapOrdered(schema.Properties) {
			if subSchema.Kind() == SchemaKindObject && !yield(NewPtr("properties", key), subSchema) {
				return
			}
		}
		for key, subSchema := range iterMapOrdered(schema.PatternProperties) {
			if subSchema.Kind() == SchemaKindObject && !yield(NewPtr("patternProperties", key), subSchema) {
				return
			}
		}
		if schema.AdditionalProperties != nil {
			if schema.AdditionalProperties.Kind() == SchemaKindObject && !yield(NewPtr("additionalProperties"), schema.AdditionalProperties) {
				return
			}
		}
		if schema.UnevaluatedProperties != nil {
			if schema.UnevaluatedProperties.Kind() == SchemaKindObject && !yield(NewPtr("unevaluatedProperties"), schema.UnevaluatedProperties) {
				return
			}
		}
		for key, subSchema := range iterMapOrdered(schema.DependentSchemas) {
			if subSchema.Kind() == SchemaKindObject && !yield(NewPtr("dependentSchemas", key), subSchema) {
				return
			}
		}
		for key, subSchema := range iterMapOrdered(schema.Defs) {
			if subSchema.Kind() == SchemaKindObject && !yield(NewPtr("$defs", key), subSchema) {
				return
			}
		}
		for key, subSchema := range iterMapOrdered(schema.Definitions) {
			if subSchema.Kind() == SchemaKindObject && !yield(NewPtr("definitions", key), subSchema) {
				return
			}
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
	for _, sub := range s.Subschemas() {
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

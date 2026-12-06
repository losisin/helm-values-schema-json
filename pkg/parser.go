package pkg

import (
	"bytes"
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"text/template"

	"github.com/losisin/helm-values-schema-json/v3/internal/omap"
)

func mergeSchemas(dest, src *Schema) *Schema {
	if dest == nil {
		return src
	}
	if src == nil {
		return dest
	}

	dest.SetKind(src.Kind())

	dest.Schema = cmp.Or(src.Schema, dest.Schema)
	dest.ID = cmp.Or(src.ID, dest.ID)
	dest.Vocabulary = mergeOrderedMap(dest.Vocabulary, src.Vocabulary)
	dest.Anchor = cmp.Or(src.Anchor, dest.Anchor)
	dest.DynamicAnchor = cmp.Or(src.DynamicAnchor, dest.DynamicAnchor)
	dest.RecursiveAnchor = cmp.Or(src.RecursiveAnchor, dest.RecursiveAnchor)
	dest.Title = cmp.Or(src.Title, dest.Title)
	dest.Description = cmp.Or(src.Description, dest.Description)
	dest.MarkdownDescription = cmp.Or(src.MarkdownDescription, dest.MarkdownDescription)
	dest.Comment = cmp.Or(src.Comment, dest.Comment)
	if src.Examples != nil {
		dest.Examples = src.Examples
	}
	dest.Deprecated = dest.Deprecated || src.Deprecated
	dest.DeprecationMessage = cmp.Or(src.DeprecationMessage, dest.DeprecationMessage)
	dest.ReadOnly = dest.ReadOnly || src.ReadOnly
	dest.WriteOnly = dest.WriteOnly || src.WriteOnly
	if src.Default != nil {
		dest.Default = src.Default
	}
	if src.Ref != "" {
		dest.Ref = src.Ref
		dest.RefReferrer = src.RefReferrer
	}
	if src.DynamicRef != "" {
		dest.DynamicRef = src.DynamicRef
		dest.DynamicRefReferrer = src.DynamicRefReferrer
	}
	dest.RecursiveRef = cmp.Or(src.RecursiveRef, dest.RecursiveRef)
	dest.Type = cmp.Or(src.Type, dest.Type)
	dest.Const = cmp.Or(src.Const, dest.Const)
	dest.Enum = mergeEnum(dest.Enum, src.Enum)
	if src.AllOf != nil {
		dest.AllOf = src.AllOf
	}
	if src.AnyOf != nil {
		dest.AnyOf = src.AnyOf
	}
	if src.OneOf != nil {
		dest.OneOf = src.OneOf
	}
	dest.Not = cmp.Or(src.Not, dest.Not)
	dest.If = cmp.Or(src.If, dest.If)
	dest.Then = cmp.Or(src.Then, dest.Then)
	dest.Else = cmp.Or(src.Else, dest.Else)
	dest.ExclusiveMaximum = cmp.Or(src.ExclusiveMaximum, dest.ExclusiveMaximum)
	dest.Maximum = cmp.Or(src.Maximum, dest.Maximum)
	dest.ExclusiveMinimum = cmp.Or(src.ExclusiveMinimum, dest.ExclusiveMinimum)
	dest.Minimum = cmp.Or(src.Minimum, dest.Minimum)
	dest.MultipleOf = cmp.Or(src.MultipleOf, dest.MultipleOf)
	dest.Pattern = cmp.Or(src.Pattern, dest.Pattern)
	dest.Format = cmp.Or(src.Format, dest.Format)
	dest.MaxLength = cmp.Or(src.MaxLength, dest.MaxLength)
	dest.MinLength = cmp.Or(src.MinLength, dest.MinLength)
	dest.ContentEncoding = cmp.Or(src.ContentEncoding, dest.ContentEncoding)
	dest.ContentMediaType = cmp.Or(src.ContentMediaType, dest.ContentMediaType)
	dest.ContentSchema = cmp.Or(src.ContentSchema, dest.ContentSchema)
	dest.MaxItems = cmp.Or(src.MaxItems, dest.MaxItems)
	dest.MinItems = cmp.Or(src.MinItems, dest.MinItems)
	dest.UniqueItems = dest.UniqueItems || src.UniqueItems
	dest.MaxContains = cmp.Or(src.MaxContains, dest.MaxContains)
	dest.MinContains = cmp.Or(src.MinContains, dest.MinContains)
	dest.Contains = cmp.Or(src.Contains, dest.Contains)
	if src.PrefixItems != nil {
		dest.PrefixItems = src.PrefixItems
	}
	dest.Items = mergeSchemas(dest.Items, src.Items)
	dest.AdditionalItems = mergeSchemas(dest.AdditionalItems, src.AdditionalItems)
	dest.UnevaluatedItems = mergeSchemas(dest.UnevaluatedItems, src.UnevaluatedItems)
	dest.Required = uniqueStringAppend(dest.Required, src.Required)
	dest.MaxProperties = cmp.Or(src.MaxProperties, dest.MaxProperties)
	dest.MinProperties = cmp.Or(src.MinProperties, dest.MinProperties)
	dest.PropertyNames = cmp.Or(src.PropertyNames, dest.PropertyNames)
	dest.Properties = mergeSchemasOrderedMap(dest.Properties, src.Properties)
	dest.PatternProperties = mergeSchemasOrderedMap(dest.PatternProperties, src.PatternProperties)
	dest.AdditionalProperties = mergeSchemas(dest.AdditionalProperties, src.AdditionalProperties)
	dest.UnevaluatedProperties = mergeSchemas(dest.UnevaluatedProperties, src.UnevaluatedProperties)
	dest.DependentRequired = mergeOrderedMap(dest.DependentRequired, src.DependentRequired)
	dest.Dependencies = cmp.Or(src.Dependencies, dest.Dependencies)
	dest.DependentSchemas = mergeSchemasOrderedMap(dest.DependentSchemas, src.DependentSchemas)
	dest.Defs = mergeSchemasOrderedMap(dest.Defs, src.Defs)
	dest.Definitions = mergeSchemasOrderedMap(dest.Definitions, src.Definitions)

	dest.RequiredByParent = dest.RequiredByParent || src.RequiredByParent
	dest.Nullable = cmp.Or(src.Nullable, dest.Nullable)
	dest.HasNonNullValue = dest.HasNonNullValue || src.HasNonNullValue
	return dest
}

func mergeEnum(dest, src []any) []any {
	for _, value := range src {
		if enumContains(dest, value) {
			continue
		}
		dest = append(dest, value)
	}
	return dest
}

func enumContains(enums []any, elem any) bool {
	for _, value := range enums {
		if reflect.DeepEqual(value, elem) {
			return true
		}
	}
	return false
}

func mergeOrderedMap[K comparable, V any](dest, src *omap.Map[K, V]) *omap.Map[K, V] {
	if src == nil {
		return dest
	}
	if dest == nil {
		dest = omap.New[K, V](src.Len())
	}
	omap.Copy(dest, src)
	return dest
}

func mergeSchemasOrderedMap(dest, src *omap.Map[string, *Schema]) *omap.Map[string, *Schema] {
	if src != nil {
		if dest == nil {
			dest = omap.New[string, *Schema](src.Len())
		}
		for defName, srcDefSchema := range src.All() {
			if destDefSchema, exists := dest.TryGet(defName); exists {
				dest.Set(defName, mergeSchemas(destDefSchema, srcDefSchema))
			} else {
				dest.Set(defName, srcDefSchema)
			}
		}
	}
	return dest
}

func ensureCompliant(schema *Schema, noAdditionalProperties, noDefaultGlobal bool, draft int) error {
	sc := schemaCompliance{
		visited:                map[*Schema]struct{}{},
		noAdditionalProperties: noAdditionalProperties,
		draft:                  draft,
	}
	if err := sc.ensureCompliantRec(nil, schema, false); err != nil {
		return err
	}

	if !noDefaultGlobal {
		addMissingGlobalProperty(schema) // only apply to schema root
	}
	return nil
}

type schemaCompliance struct {
	visited                map[*Schema]struct{}
	noAdditionalProperties bool
	draft                  int
}

// ensureCompliantRec walks the schema. The appliedInPlace flag says whether this schema
// validates the same instance location as the schema holding it; see [isAppliedInPlace].
func (sc *schemaCompliance) ensureCompliantRec(ptr Ptr, schema *Schema, appliedInPlace bool) error {
	if schema == nil {
		return nil
	}

	// If we've already visited this schema, we've found a circular reference
	if hasKey(sc.visited, schema) {
		return fmt.Errorf("%s: circular reference detected in schema", ptr)
	}

	// Mark the current schema as visited
	sc.visited[schema] = struct{}{}
	defer delete(sc.visited, schema)

	for path, sub := range schema.Subschemas {
		// continue recursively
		if err := sc.ensureCompliantRec(ptr.AddSmall(path), sub, isAppliedInPlace(path)); err != nil {
			return err
		}
	}

	if schema.Kind().IsBool() {
		return nil
	}

	if sc.noAdditionalProperties && !appliedInPlace && schema.Type.IsObject() {
		setNoAdditionalProperties(schema, sc.draft)
	}

	switch {
	case len(schema.AllOf) > 0,
		len(schema.AnyOf) > 0,
		len(schema.OneOf) > 0,
		schema.Not != nil,
		schema.Const != nil:
		// These fields collide with "type"
		schema.Type = TypeUnset
	}

	if sc.draft <= 7 && schema.Ref != "" {
		schemaClone := *schema
		schemaClone.Ref = ""
		if !schemaClone.IsZero() {
			// Preserve $defs and definitions at root level
			defs := schema.Defs
			definitions := schema.Definitions
			schemaClone.Defs = nil
			schemaClone.Definitions = nil

			// Update internal references in the clone to point to the new location
			updateInternalRefsForDraft7(&schemaClone, Ptr{"allOf", "0"})

			*schema = Schema{
				AllOf: []*Schema{
					&schemaClone,
					{Ref: schema.Ref},
				},
				Defs:        defs,
				Definitions: definitions,
			}
		}
	}

	return nil
}

// setNoAdditionalProperties attempts to set "additionalProperties: false",
// to apply the "--no-additional-properties" config. With some caveats:
//
//   - If the schema has an in-place applicator ($ref, allOf, anyOf, oneOf, if/then/else),
//     then set "unevaluatedProperties: false" instead, as "additionalProperties: false"
//     does not account for the properties added by such applicators.
//
//   - On draft 7 and earlier, which has no "unevaluatedProperties",
//     nothing is set and the schema is left open.
//
//   - If "additionalProperties" or "unevaluatedProperties" is already set,
//     then do nothing.
//
// See issues [#317] and [#324].
//
// [#317]: https://github.com/losisin/helm-values-schema-json/issues/317
// [#324]: https://github.com/losisin/helm-values-schema-json/issues/324
func setNoAdditionalProperties(schema *Schema, draft int) {
	if hasInPlaceApplicator(schema) {
		if draft >= 2019 && schema.AdditionalProperties == nil && schema.UnevaluatedProperties == nil {
			schema.UnevaluatedProperties = SchemaFalse()
		}
		return
	}
	if schema.AdditionalProperties == nil {
		schema.AdditionalProperties = SchemaFalse()
	}
}

// applyNullable adds or removes "null" on all subschemas that represent Helm values keys,
// based on the "--nullable" setting and any explicit "# @schema nullable" annotation.
// Setting a key to null is how Helm deletes it, so only object keys are affected.
// The given schema itself is skipped, as the Helm values root is always an object.
func applyNullable(schema *Schema, setting Nullable) {
	for path, subSchema := range schema.Subschemas {
		switch path.keyword {
		case "properties", "patternProperties", "additionalProperties", "unevaluatedProperties":
			// These represent object keys, which Helm allows deleting by setting to null
			applyNullable(subSchema, setting)
			required := path.keyword == "properties" && slices.Contains(schema.Required, path.prop)
			applyNullablePropertyKey(subSchema, required, setting)
		case "allOf", "anyOf", "oneOf", "then", "else", "$defs", "definitions":
			// Not keys themselves, but their properties are. Nullability of
			// in-place applicators is handled by their parent, and of $defs
			// by wrapping the "$ref" that points to them.
			applyNullable(subSchema, setting)
		case "items", "prefixItems", "additionalItems", "unevaluatedItems":
			// Helm doesn't delete nulls in arrays, so only apply
			// explicit "# @schema nullable" annotations in here
			applyNullable(subSchema, NullableNone)
			applyNullablePropertyKey(subSchema, false, NullableNone)
		default:
			// Skip keywords that don't represent values keys,
			// or where null would change the meaning, such as "not" and "if".
		}
	}
}

func applyNullablePropertyKey(schema *Schema, required bool, setting Nullable) {
	nullable, ok := resolveNullable(schema, required, setting)
	if !ok {
		return
	}
	if !nullable {
		if schema.Type == TypeUnset {
			schema.Type = TypeAny.Without(TypeNull)
		} else {
			schema.Type.Delete(TypeNull)
		}
		schema.Enum = slices.DeleteFunc(schema.Enum, func(v any) bool { return v == nil })
		return
	}

	if len(schema.Enum) > 0 && !slices.Contains(schema.Enum, nil) {
		schema.Enum = append(schema.Enum, nil)
	}
	// Wrapping moves the "anyOf", so only one of these may apply
	if needsNullableWrap(schema) {
		wrapNullable(schema)
	} else if len(schema.AnyOf) > 0 {
		schema.AnyOf = append(schema.AnyOf, &Schema{Type: TypeNull})
	}
	// Unset type means "allow any", so adding "null" would restrict it
	if schema.Type != TypeUnset {
		schema.Type.Add(TypeNull)
	}
}

// resolveNullable returns the explicit nullable annotation if set,
// or else the default from the setting. The ok result is false when
// nothing should be changed.
func resolveNullable(schema *Schema, required bool, setting Nullable) (nullable, ok bool) {
	switch {
	case schema.Nullable != nil:
		return *schema.Nullable, true
	case setting != NullableAll && setting != NullableAuto,
		// Helm only deletes keys set to null when they have a non-null default
		setting == NullableAuto && !schema.HasNonNullValue,
		// Helm deletes keys set to null before validating, so required would fail anyway
		required,
		// Null would never match the const anyway
		schema.Const != nil:
		return false, false
	default:
		return true, true
	}
}

// needsNullableWrap reports whether the schema has keywords that may reject null,
// which a sibling "type" cannot override.
func needsNullableWrap(schema *Schema) bool {
	return schema.Ref != "" ||
		schema.DynamicRef != "" ||
		schema.RecursiveRef != "" ||
		len(schema.AllOf) > 0 ||
		len(schema.OneOf) > 0 ||
		schema.If != nil ||
		schema.Then != nil ||
		schema.Else != nil ||
		schema.Const != nil
}

// wrapNullable moves the keywords that may reject null into
// "anyOf: [{type: null}, {...}]".
func wrapNullable(schema *Schema) {
	inner := &Schema{AnyOf: schema.AnyOf}
	// Copied, as [ensureCompliant] drops "type" from the outer schema because of the "anyOf".
	// Skipped for references, as the referenced schema knows the type better than the
	// one inferred from the value, e.g. "type: null" from an empty value.
	if schema.Ref == "" && schema.DynamicRef == "" && schema.RecursiveRef == "" {
		inner.Type = schema.Type
		// Already allowed by the outer "anyOf", and would otherwise
		// make the inner schema only allow null for empty values
		inner.Type.Delete(TypeNull)
	}
	// Type-specific keywords (e.g. "properties", "minLength") ignore null, so they stay.
	// "not" may reject null, but that's left to the user.
	move(&inner.Ref, &schema.Ref)
	move(&inner.RefReferrer, &schema.RefReferrer)
	move(&inner.DynamicRef, &schema.DynamicRef)
	move(&inner.DynamicRefReferrer, &schema.DynamicRefReferrer)
	move(&inner.RecursiveRef, &schema.RecursiveRef)
	move(&inner.AllOf, &schema.AllOf)
	move(&inner.OneOf, &schema.OneOf)
	move(&inner.If, &schema.If)
	move(&inner.Then, &schema.Then)
	move(&inner.Else, &schema.Else)
	move(&inner.Const, &schema.Const)
	schema.AnyOf = []*Schema{{Type: TypeNull}, inner}
}

func move[T any](dst, src *T) {
	*dst = *src
	var zero T
	*src = zero
}

func applyMarkdownDescription(schema *Schema, setting MarkdownDescription) {
	for _, subSchema := range schema.Subschemas {
		applyMarkdownDescription(subSchema, setting)
	}

	switch setting {
	case MarkdownDescriptionKeep:
		// do nothing
	case MarkdownDescriptionCopy:
		if schema.MarkdownDescription == "" {
			schema.MarkdownDescription = schema.Description
		}
	case MarkdownDescriptionOnly:
		if schema.MarkdownDescription == "" {
			schema.MarkdownDescription = schema.Description
		}
		schema.Description = ""
	case MarkdownDescriptionDrop:
		schema.MarkdownDescription = ""
	}
}

// hasInPlaceApplicator reports whether the schema has an applicator contributing
// properties that "additionalProperties" cannot see but "unevaluatedProperties" can.
// "not" is excluded, as a negation contributes none.
func hasInPlaceApplicator(schema *Schema) bool {
	return schema.Ref != "" ||
		schema.DynamicRef != "" ||
		schema.RecursiveRef != "" ||
		len(schema.AllOf) > 0 ||
		len(schema.AnyOf) > 0 ||
		len(schema.OneOf) > 0 ||
		!schema.DependentSchemas.IsZero() ||
		schema.If != nil
}

// isAppliedInPlace reports whether a subschema's relative pointer, as yielded by
// [Schema.Subschemas], reaches it through an in-place applicator.
//
// Such a subschema cannot see the properties contributed alongside it, so closing it
// would reject them. Closing the instance location is the applying schema's job,
// see [setNoAdditionalProperties].
func isAppliedInPlace(path SmallPtr) bool {
	switch path.keyword {
	case "allOf", "anyOf", "oneOf",
		"not", "if", "then", "else",
		"dependentSchemas",
		// "$defs"/"definitions" are included because their entries are only ever
		// reached through a "$ref", which applies them in place as well.
		"$defs", "definitions":
		return true
	default:
		return false
	}
}

// updateInternalRefsForDraft7 updates internal JSON pointer references after
// restructuring a schema for draft-07 compatibility. When a schema is wrapped
// in allOf, references like "#/properties/foo" need to become "#/allOf/0/properties/foo".
func updateInternalRefsForDraft7(schema *Schema, newRootPath Ptr) {
	for _, subSchema := range schema.Subschemas {
		updateInternalRefsForDraft7(subSchema, newRootPath)
	}

	// Only update internal references (those starting with "#/")
	// Skip references to $defs/$definitions as they stay at root
	if strings.HasPrefix(schema.Ref, "#/") &&
		!strings.HasPrefix(schema.Ref, "#/$defs/") &&
		!strings.HasPrefix(schema.Ref, "#/definitions/") {

		// Update the reference to point to the new location
		schema.Ref = "#" + newRootPath.String() + strings.TrimPrefix(schema.Ref, "#")
	}
}

func updateRefK8sAlias(schema *Schema, urlTemplate, version string) error {
	urlFunc := sync.OnceValues(func() (string, error) {
		if version == "" {
			return "", fmt.Errorf(`must set k8sSchemaVersion config when using "$ref: $k8s/...". For example pass --k8s-schema-version=v1.33.1 flag`)
		}
		tpl, err := template.New("").Parse(urlTemplate)
		if err != nil {
			return "", fmt.Errorf("parse k8sSchemaURL template: %w", err)
		}
		var buf bytes.Buffer
		if err := tpl.Execute(&buf, struct{ K8sSchemaVersion string }{K8sSchemaVersion: version}); err != nil {
			return "", fmt.Errorf("template k8sSchemaURL: %w", err)
		}
		return buf.String(), nil
	})
	return updateRefK8sAliasRec(nil, schema, urlFunc)
}

func updateRefK8sAliasRec(ptr Ptr, schema *Schema, urlFunc func() (string, error)) error {
	for path, sub := range schema.Subschemas {
		// continue recursively
		if err := updateRefK8sAliasRec(ptr.AddSmall(path), sub, urlFunc); err != nil {
			return err
		}
	}

	withoutFragment, _, _ := strings.Cut(schema.Ref, "#")
	if withoutFragment == "$k8s" || withoutFragment == "$k8s/" {
		return fmt.Errorf("%s: invalid $k8s schema alias: must have a path but only got %q", ptr, schema.Ref)
	}

	withoutAlias, ok := strings.CutPrefix(schema.Ref, "$k8s/")
	if !ok {
		return nil
	}

	urlPrefix, err := urlFunc()
	if err != nil {
		return fmt.Errorf("%s: %w", ptr, err)
	}

	schema.Ref = fmt.Sprintf("%s/%s", strings.TrimSuffix(urlPrefix, "/"), withoutAlias)
	return nil
}

// addMissingGlobalProperty adds /properties/global in case
// the resulting does not allow additional object properties
func addMissingGlobalProperty(schema *Schema) {
	switch {
	case
		// ignore invalid argument
		schema == nil,
		// "global" property already set
		schema.Properties.Has("global"),
		// neither keyword closes the schema, so "global" is allowed as-is
		!rejectsGlobalObject(schema.AdditionalProperties) && !rejectsGlobalObject(schema.UnevaluatedProperties):
		return
	}

	if schema.Properties == nil {
		schema.Properties = &omap.Map[string, *Schema]{}
	}
	schema.Properties.Set("global", defaultGlobal())
}

// rejectsGlobalObject reports whether the given "additionalProperties" or
// "unevaluatedProperties" subschema would reject Helm's special "global" object value.
// A schema closed by either keyword needs /properties/global spelled out; see
// [addMissingGlobalProperty] and [setNoAdditionalProperties].
func rejectsGlobalObject(schema *Schema) bool {
	switch {
	case
		// keyword not set at all
		schema == nil,
		// `true`
		schema.Kind() == SchemaKindTrue,
		// `{"type": ["object", ...]}`
		schema.Kind() != SchemaKindFalse && schema.Type.IsObject(),
		// `{"type": null}` (aka "allow any type")
		schema.Kind() != SchemaKindFalse && schema.Type == TypeUnset:
		return false
	}
	return true
}

// defaultGlobal returns the default "global" property subschema used by [addMissingGlobalProperty].
func defaultGlobal() *Schema {
	return &Schema{
		Type:        TypeObject | TypeNull,
		Comment:     "Added automatically by 'helm schema' to allow this chart to be used as a Helm dependency, as this schema would otherwise not allow Helm's special 'global' values key.",
		Description: "Global values shared between all subcharts",
	}
}

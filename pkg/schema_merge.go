package pkg

import (
	"cmp"
	"reflect"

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
		dest.DefaultShorthand = src.DefaultShorthand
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
	if src.Const != nil {
		dest.Const = src.Const
		dest.ConstShorthand = src.ConstShorthand
	}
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
	dest.SkipProperties = cmp.Or(src.SkipProperties, dest.SkipProperties)
	dest.MergeProperties = cmp.Or(src.MergeProperties, dest.MergeProperties)
	dest.Hidden = cmp.Or(src.Hidden, dest.Hidden)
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

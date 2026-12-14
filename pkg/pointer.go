package pkg

import (
	"iter"
	"slices"
	"strconv"
	"strings"
)

// Ptr is a JSON Ptr [https://datatracker.ietf.org/doc/html/rfc6901].
//
// The type is meant to be used in an immutable way, where all methods
// return a new pointer with the appropriate changes.
//
// A nil value is equivalent to an empty path: "/"
//
// Each slice element is an unescaped segment. It is therefore fully valid to
// construct a Ptr literal:
//
//	Ptr{"foo", "bar"}.String() => "/foo/bar"
//	Ptr{"foo/bar"}.String() => "/foo~1bar"
type Ptr []string

func ParsePtr(path string) Ptr {
	path = strings.TrimPrefix(path, "#")
	path = strings.TrimPrefix(path, "/")
	if path == "" {
		return nil
	}
	split := strings.Split(path, "/")
	// strings.Replacer.Replace always allocates, so avoid when possible
	if strings.Contains(path, "~") {
		for i := range split {
			if strings.Contains(split[i], "~") {
				split[i] = pointerReplacerReverse.Replace(split[i])
			}
		}
	}
	return Ptr(split)
}

// pointerReplacer contains the replcements defined in https://datatracker.ietf.org/doc/html/rfc6901#section-3
var pointerReplacer = strings.NewReplacer(
	"~", "~0",
	"/", "~1",
)

var pointerReplacerReverse = strings.NewReplacer(
	"~0", "~",
	"~1", "/",
)

func (p Ptr) Prop(name ...string) Ptr {
	return append(p, name...)
}

func (p Ptr) Item(index ...int) Ptr {
	for _, i := range index {
		p = append(p, strconv.Itoa(i))
	}
	return p
}

func (p Ptr) Add(other ...Ptr) Ptr {
	for _, o := range other {
		p = append(p, o...)
	}
	return p
}

func (p Ptr) AddSmall(small SmallPtr) Ptr {
	switch small.kind {
	case smallPtrProp:
		return append(p, small.keyword, small.prop)
	case smallPtrItem:
		return append(p, small.keyword, strconv.Itoa(small.item))
	default:
		return append(p, small.keyword)
	}
}

func (p Ptr) HasPrefix(prefix Ptr) bool {
	if len(prefix) > len(p) {
		return false
	}
	return slices.Equal(p[:len(prefix)], prefix)
}

func (p Ptr) CutPrefix(prefix Ptr) (after Ptr, ok bool) {
	if !p.HasPrefix(prefix) {
		return p, false
	}
	return p[len(prefix):], true
}

func (p Ptr) Equals(other Ptr) bool {
	if len(other) != len(p) {
		return false
	}
	return slices.Equal(p, other)
}

// String returns a slash-delimited string of the pointer,
// where each segment is escaped according to RFC 6901.
//
// Example:
//
//	Ptr{"foo", "bar"}.String()
//	// => "/foo/bar"
//	Ptr{"foo/bar", "moo~doo"}.String()
//	// => "/foo~1bar/moo~0doo"
func (p Ptr) String() string {
	if len(p) == 0 {
		return "/"
	}
	var sb strings.Builder
	for _, s := range p {
		sb.WriteByte('/')
		// strings.Replacer.WriteString doesn't allocate when there's nothing to replace,
		// and writing to a strings.Builder never returns an error
		_, _ = pointerReplacer.WriteString(&sb, s)
	}
	return sb.String()
}

type ResolvedSchema struct {
	Ptr    Ptr
	Schema *Schema
}

// Resolve returns all of the matched subschemas.
// The last slice element is the deepest subschema along the pointer's path.
//
// For example:
//
//	Resolve(schema, ParsePtr("/$defs/foo/items/type"))
//	// => []*Schema{ "/$defs", "/$defs/foo", "/$defs/foo/items" }
func (ptr Ptr) Resolve(schema *Schema) []ResolvedSchema {
	if schema == nil {
		return nil
	}
	// Each step consumes at least one segment, so this avoids growing the slice
	return slices.AppendSeq(make([]ResolvedSchema, 0, len(ptr)+1), ptr.resolveSeq(schema))
}

// ResolveExact returns the subschema at the pointer's path,
// or nil if the full path does not exist.
func (ptr Ptr) ResolveExact(schema *Schema) *Schema {
	var last ResolvedSchema
	for resolved := range ptr.resolveSeq(schema) {
		last = resolved
	}
	if len(last.Ptr) != len(ptr) {
		return nil
	}
	return last.Schema
}

// resolveSeq yields the matched subschemas, from the root schema
// to the deepest subschema along the pointer's path.
func (ptr Ptr) resolveSeq(schema *Schema) iter.Seq[ResolvedSchema] {
	return func(yield func(ResolvedSchema) bool) {
		var offset int
		for schema != nil {
			if !yield(ResolvedSchema{ptr[:offset], schema}) {
				return
			}
			ptrRest := ptr[offset:]

			if len(ptrRest) == 0 {
				return
			} else if s, ok := ptrRest.resolveField(schema); ok {
				offset += 1
				schema = s
				continue
			}

			if len(ptrRest) < 2 {
				return
			} else if s, ok := ptrRest.resolveMap(schema); ok {
				offset += 2
				schema = s
			} else if s, ok := ptrRest.resolveSlice(schema); ok {
				offset += 2
				schema = s
			} else {
				return
			}
		}
	}
}

func (ptr Ptr) resolveField(schema *Schema) (*Schema, bool) {
	switch ptr[0] {
	case "additionalItems":
		return schema.AdditionalItems, true
	case "additionalProperties":
		return schema.AdditionalProperties, true
	case "items":
		return schema.Items, true
	case "not":
		return schema.Not, true
	default:
		return nil, false
	}
}

func (ptr Ptr) resolveMap(schema *Schema) (*Schema, bool) {
	switch ptr[0] {
	case "$defs":
		return schema.Defs.Get(ptr[1]), true
	case "definitions":
		return schema.Definitions.Get(ptr[1]), true
	case "patternProperties":
		return schema.PatternProperties.Get(ptr[1]), true
	case "properties":
		return schema.Properties.Get(ptr[1]), true
	default:
		return nil, false
	}
}

func (ptr Ptr) resolveSlice(schema *Schema) (*Schema, bool) {
	index, err := strconv.Atoi(ptr[1])
	if err != nil {
		return nil, false
	}
	switch ptr[0] {
	case "allOf":
		return tryIndex(schema.AllOf, index), true
	case "anyOf":
		return tryIndex(schema.AnyOf, index), true
	case "oneOf":
		return tryIndex(schema.OneOf, index), true
	default:
		return nil, false
	}
}

func NewSmallPtr(keyword string) SmallPtr {
	return SmallPtr{keyword: keyword, kind: smallPtrKeyword}
}

func NewSmallPtrProp(keyword, prop string) SmallPtr {
	return SmallPtr{keyword: keyword, prop: prop, kind: smallPtrProp}
}

func NewSmallPtrItem(keyword string, item int) SmallPtr {
	return SmallPtr{keyword: keyword, item: item, kind: smallPtrItem}
}

type smallPtrKind byte

const (
	smallPtrKeyword smallPtrKind = iota // e.g "not", "items"
	smallPtrProp                        // e.g "properties"
	smallPtrItem                        // e.g "allOf"
)

// SmallPtr is used for zero-allocation pointer in fast paths, only used for building a proper [Ptr]
type SmallPtr struct {
	keyword string
	prop    string
	item    int
	kind    smallPtrKind
}

func (p SmallPtr) String() string {
	return Ptr(nil).AddSmall(p).String()
}

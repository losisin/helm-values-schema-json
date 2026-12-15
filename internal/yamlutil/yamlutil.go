package yamlutil

import (
	"reflect"
	"strconv"

	"go.yaml.in/yaml/v3"
)

// Consts are copied from [go.yaml.in/yaml/v3] source code.
const (
	nullTag      = "!!null"
	boolTag      = "!!bool"
	strTag       = "!!str"
	intTag       = "!!int"
	floatTag     = "!!float"
	timestampTag = "!!timestamp"
	seqTag       = "!!seq"
	mapTag       = "!!map"
	binaryTag    = "!!binary"
	mergeTag     = "!!merge"
)

// Node returns a [yaml.Node] based on the given any value.
func Node(value any, opts ...Option) (*yaml.Node, error) {
	switch value := value.(type) {
	// fast paths for some commonly used types
	case nil:
		return Nil(opts...), nil
	case string:
		return String(value, opts...), nil
	case bool:
		return Bool(value, opts...), nil
	case int:
		return Int(value, opts...), nil
	case int32:
		return Int(int(value), opts...), nil
	case int16:
		return Int(int(value), opts...), nil
	case int8:
		return Int(int(value), opts...), nil
	case uint:
		return Uint(value, opts...), nil
	case uint32:
		return Uint(uint(value), opts...), nil
	case uint16:
		return Uint(uint(value), opts...), nil
	case uint8:
		return Uint(uint(value), opts...), nil
	case float32:
		return Float32(value, opts...), nil
	case float64:
		return Float64(value, opts...), nil
	}

	reflectValue := reflect.ValueOf(value)
	switch reflectValue.Kind() {
	case reflect.Slice:
		items := make([]*yaml.Node, reflectValue.Len())
		for i := range cap(items) {
			node, err := Node(reflectValue.Index(i).Interface())
			if err != nil {
				return nil, err
			}
			items[i] = node
		}
		return Apply(Seq(items...), opts...), nil
	case reflect.Map:
		items := make([]*yaml.Node, 0, reflectValue.Len()*2)
		mapIter := reflectValue.MapRange()
		for mapIter.Next() {
			keyNode, err := Node(mapIter.Key().Interface())
			if err != nil {
				return nil, err
			}
			items = append(items, keyNode)
			valueNode, err := Node(mapIter.Value().Interface())
			if err != nil {
				return nil, err
			}
			items = append(items, valueNode)
		}
		return Apply(Map(items...), opts...), nil
	}

	// Fallback "catch-all" path
	b, err := yaml.Marshal(value)
	if err != nil {
		return nil, err
	}
	var node yaml.Node
	if err := yaml.Unmarshal(b, &node); err != nil {
		return nil, err
	}
	return Apply(node.Content[0], opts...), nil
}

func Nil(opts ...Option) *yaml.Node {
	return Apply(&yaml.Node{Kind: yaml.ScalarNode, Tag: nullTag, Value: "null"}, opts...)
}

func Bool(v bool, opts ...Option) *yaml.Node {
	return Apply(&yaml.Node{Kind: yaml.ScalarNode, Tag: boolTag, Value: strconv.FormatBool(v)}, opts...)
}

func String(v string, opts ...Option) *yaml.Node {
	return Apply(&yaml.Node{Kind: yaml.ScalarNode, Tag: strTag, Value: v}, opts...)
}

func Int(v int, opts ...Option) *yaml.Node {
	return Apply(&yaml.Node{Kind: yaml.ScalarNode, Tag: intTag, Value: strconv.FormatInt(int64(v), 10)}, opts...)
}

func Uint(v uint, opts ...Option) *yaml.Node {
	return Apply(&yaml.Node{Kind: yaml.ScalarNode, Tag: intTag, Value: strconv.FormatUint(uint64(v), 10)}, opts...)
}

func Float32(v float32, opts ...Option) *yaml.Node {
	return Apply(&yaml.Node{Kind: yaml.ScalarNode, Tag: floatTag, Value: strconv.FormatFloat(float64(v), 'f', -1, 32)}, opts...)
}

func Float64(v float64, opts ...Option) *yaml.Node {
	return Apply(&yaml.Node{Kind: yaml.ScalarNode, Tag: floatTag, Value: strconv.FormatFloat(float64(v), 'f', -1, 64)}, opts...)
}

func Map(kv ...*yaml.Node) *yaml.Node {
	return &yaml.Node{
		Kind:    yaml.MappingNode,
		Content: kv,
	}
}

func Seq(items ...*yaml.Node) *yaml.Node {
	return &yaml.Node{
		Kind:    yaml.SequenceNode,
		Content: items,
	}
}

// MergeKey returns a YAML merge key ("<<"), for merging mappings into a [Map].
func MergeKey(opts ...Option) *yaml.Node {
	return Apply(&yaml.Node{Kind: yaml.ScalarNode, Tag: mergeTag, Value: "<<"}, opts...)
}

type Option struct {
	lineComment *string
	headComment *string
	footComment *string
}

func Apply(node *yaml.Node, opts ...Option) *yaml.Node {
	for _, opt := range opts {
		opt.Apply(node)
	}
	return node
}

func (o Option) Apply(node *yaml.Node) {
	switch {
	case o.lineComment != nil:
		node.LineComment = *o.lineComment
	case o.headComment != nil:
		node.HeadComment = *o.headComment
	case o.footComment != nil:
		node.FootComment = *o.footComment
	}
}

func WithLineComment(comment string) Option { return Option{lineComment: &comment} }
func WithHeadComment(comment string) Option { return Option{headComment: &comment} }
func WithFootComment(comment string) Option { return Option{footComment: &comment} }

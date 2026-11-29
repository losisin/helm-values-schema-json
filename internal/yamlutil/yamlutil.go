package yamlutil

import (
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

func Float64(v float32, opts ...Option) *yaml.Node {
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

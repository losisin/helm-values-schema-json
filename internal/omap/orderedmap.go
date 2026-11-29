package omap

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"iter"
	"slices"

	"github.com/losisin/helm-values-schema-json/v2/internal/yamlutil"
	"go.yaml.in/yaml/v3"
)

// Map is an ordered map implementation.
//
// Iterating over keys will return same order as they were inserted in.
type Map[K comparable, V any] struct {
	keys   []K
	values []V
}

var (
	_ json.MarshalerTo     = Map[string, int]{}
	_ json.UnmarshalerFrom = &Map[string, int]{}
	_ yaml.Marshaler       = Map[string, int]{}
	_ yaml.Unmarshaler     = &Map[string, int]{}
)

func New[K comparable, V any](capacity int) *Map[K, V] {
	return &Map[K, V]{
		keys:   make([]K, 0, capacity),
		values: make([]V, 0, capacity),
	}
}

func Copy[K comparable, V any](dst, src *Map[K, V]) {
	for k, v := range src.All() {
		dst.Set(k, v)
	}
}

func (m *Map[K, V]) Len() int {
	if m == nil {
		return 0
	}
	return len(m.keys)
}

func (m *Map[K, V]) Cap() int {
	if m == nil {
		return 0
	}
	return cap(m.keys)
}

func (m *Map[K, V]) IsZero() bool {
	return m.Len() == 0
}

func (m *Map[K, V]) Set(key K, value V) {
	if m == nil {
		panic("assignment to entry in nil ordered map")
	}
	index := slices.Index(m.keys, key)
	if index == -1 {
		m.keys = append(m.keys, key)
		m.values = append(m.values, value)
	} else {
		m.keys[index] = key
		m.values[index] = value
	}
}

func (m *Map[K, V]) Get(key K) V {
	if m == nil {
		var zero V
		return zero
	}
	index := slices.Index(m.keys, key)
	if index == -1 {
		var zero V
		return zero
	}
	return m.values[index]
}

func (m *Map[K, V]) TryGet(key K) (V, bool) {
	if m == nil {
		var zero V
		return zero, false
	}
	index := slices.Index(m.keys, key)
	if index == -1 {
		var zero V
		return zero, false
	}
	return m.values[index], true
}

func (m *Map[K, V]) Has(key K) bool {
	if m == nil {
		return false
	}
	return slices.Contains(m.keys, key)
}

func (m *Map[K, V]) Delete(key K) bool {
	if m == nil {
		panic("deletion of entry in nil ordered map")
	}
	index := slices.Index(m.keys, key)
	if index == -1 {
		return false
	}
	m.keys = slices.Delete(m.keys, index, index+1)
	m.values = slices.Delete(m.values, index, index+1)
	return true
}

func (m *Map[K, V]) Clear() {
	if m == nil {
		return
	}
	clear(m.keys)
	clear(m.values)
	m.keys = m.keys[:0]
	m.values = m.values[:0]
}

func (m *Map[K, V]) All() iter.Seq2[K, V] {
	if m == nil {
		return func(yield func(K, V) bool) {}
	}
	return func(yield func(K, V) bool) {
		for i, k := range m.keys {
			if !yield(k, m.values[i]) {
				return
			}
		}
	}
}

func (m *Map[K, V]) Keys() iter.Seq[K] {
	if m == nil {
		return func(yield func(K) bool) {}
	}
	return func(yield func(K) bool) {
		for _, k := range m.keys {
			if !yield(k) {
				return
			}
		}
	}
}

func (m *Map[K, V]) Values() iter.Seq[V] {
	if m == nil {
		return func(yield func(V) bool) {}
	}
	return func(yield func(V) bool) {
		for _, v := range m.values {
			if !yield(v) {
				return
			}
		}
	}
}

// MarshalJSONTo implements [json.MarshalerTo].
func (m Map[K, V]) MarshalJSONTo(enc *jsontext.Encoder) error {
	_ = enc.WriteToken(jsontext.BeginObject) // realistically never fails, and we'll catch errors on next WriteToken
	for k, v := range m.All() {
		if err := json.MarshalEncode(enc, k); err != nil {
			return fmt.Errorf("key: %w", err)
		}
		if err := json.MarshalEncode(enc, v); err != nil {
			return fmt.Errorf("value: %w", err)
		}
	}
	return enc.WriteToken(jsontext.EndObject)
}

// UnmarshalJSONFrom implements [json.UnmarshalerFrom].
func (m *Map[K, V]) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	tok, _ := dec.ReadToken() // can't error, as first token has already been peeked
	switch tok.Kind() {
	case jsontext.KindNull:
		m.Clear()
		return nil
	case jsontext.KindBeginArray:
		// custom error message, instead of "unexpected JSON ["
		return fmt.Errorf("unexpected JSON array")
	case jsontext.KindBeginObject:
		// good, let's continue
	default:
		return fmt.Errorf("unexpected JSON %s", tok.Kind())
	}

	for {
		if dec.PeekKind() == jsontext.KindEndObject {
			_, err := dec.ReadToken()
			return err
		}
		var key K
		if err := json.UnmarshalDecode(dec, &key); err != nil {
			return fmt.Errorf("key: %w", err)
		}
		var value V
		if err := json.UnmarshalDecode(dec, &value); err != nil {
			return fmt.Errorf("value: %w", err)
		}
		m.Set(key, value)
	}
}

// MarshalYAML implements [yaml.Marshaler].
func (m Map[K, V]) MarshalYAML() (any, error) {
	var mapEntries []*yaml.Node
	for k, v := range m.All() {
		key, err := yamlutil.Node(k)
		if err != nil {
			return nil, fmt.Errorf("key: %w", err)
		}
		value, err := yamlutil.Node(v)
		if err != nil {
			return nil, fmt.Errorf("value: %w", err)
		}
		mapEntries = append(mapEntries, key, value)
	}
	return yamlutil.Map(mapEntries...), nil
}

// UnmarshalYAML implements [yaml.Unmarshaler].
func (m *Map[K, V]) UnmarshalYAML(data *yaml.Node) error {
	if data.Kind != yaml.MappingNode {
		return fmt.Errorf("cannot unmarshal YAML %s into Go %T", data.ShortTag(), m)
	}
	for i := 0; i+1 < len(data.Content); i += 2 {
		keyNode := data.Content[i]
		valueNode := data.Content[i+1]

		var key K
		if err := keyNode.Decode(&key); err != nil {
			return fmt.Errorf("key: %w", err)
		}
		var value V
		if err := valueNode.Decode(&value); err != nil {
			return fmt.Errorf("value: %w", err)
		}

		m.Set(key, value)
	}
	return nil
}

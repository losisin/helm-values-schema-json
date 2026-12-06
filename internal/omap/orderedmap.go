package omap

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"iter"
	"slices"

	"github.com/losisin/helm-values-schema-json/v3/internal/yamlutil"
	"go.yaml.in/yaml/v3"
)

// Entry is a helper type, useful when constructing new [Map] instances,
// such as in unit tests.
type Entry[K comparable, V any] struct {
	Key   K
	Value V
}

// E is a helper function, useful when constructing new [Map] from
// literals in unit tests. Use this together with [Of].
func E[K comparable, V any](key K, value V) Entry[K, V] { return Entry[K, V]{key, value} }

// Of is a helper function, useful when constructing new [Map] from literals
// in unit tests. Use this together with [E].
func Of[K comparable, V any](entries ...Entry[K, V]) *Map[K, V] {
	omap := New[K, V](len(entries))
	for _, entry := range entries {
		omap.Set(entry.Key, entry.Value)
	}
	return omap
}

// Map is an ordered map implementation.
//
// Iterating over keys will return same order as they were inserted in.
//
// Map is not multithread safe.
type Map[K comparable, V any] struct {
	keys   []K
	values []V
	iters  int
}

var (
	_ json.MarshalerTo     = Map[string, int]{}
	_ json.UnmarshalerFrom = &Map[string, int]{}
	_ yaml.Marshaler       = Map[string, int]{}
	_ yaml.Unmarshaler     = &Map[string, int]{}
)

// New creates a new map with a given capacity.
//
// To create an empty map with no specific capacity, use new(omap.Map[K, V]) instead
func New[K comparable, V any](capacity int) *Map[K, V] {
	return &Map[K, V]{
		keys:   make([]K, 0, capacity),
		values: make([]V, 0, capacity),
	}
}

// Copy will set all key-value pairs found in src and write them to dst.
func Copy[K comparable, V any](dst, src *Map[K, V]) {
	for k, v := range src.All() {
		dst.Set(k, v)
	}
}

// Len returns the current number of entries in the map.
func (m *Map[K, V]) Len() int {
	if m == nil {
		return 0
	}
	return len(m.keys)
}

// Cap returns the current capacity of the map.
// The map auto-grows when full. So no need to keep track of the cap.
func (m *Map[K, V]) Cap() int {
	if m == nil {
		return 0
	}
	return cap(m.keys)
}

// IsZero returns true when there are no elements in the map.
func (m *Map[K, V]) IsZero() bool {
	return m.Len() == 0
}

// Set inserts a value into the map.
//
//   - If it is an unused key, then the pair is added to the end.
//   - If the key was already in use, then the previous value is updated in-place.
//
// Panics if map is nil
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

// appendUnchecked adds a key-value pair into the map, without checking
// if the key already exists.
//
// The caller is responsible for guaranteeing the key is not already set,
// and that the map is not nil.
func (m *Map[K, V]) appendUnchecked(key K, value V) {
	m.keys = append(m.keys, key)
	m.values = append(m.values, value)
}

// Get returns the value mapped to the given key.
// If the key is not found, then the zero value is returned.
//
// Returns zero value if map is nil.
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

// Get returns the value mapped to the given key, and true when found.
// If the key is not found, then the zero value and false is returned.
//
// Returns zero value and false if map is nil.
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

// Has returns true if the given key is found in the map.
//
// Returns false if map is nil.
func (m *Map[K, V]) Has(key K) bool {
	if m == nil {
		return false
	}
	return slices.Contains(m.keys, key)
}

// Delete removes a key-value pair from the map.
//
// Panics if map is nil, or if called during an iterator ([Map.All], [Map.Keys], [Map.Values]).
func (m *Map[K, V]) Delete(key K) bool {
	if m == nil {
		panic("deletion of entry in nil ordered map")
	}
	if m.iters != 0 {
		panic("must not delete from map while it is being iterated")
	}
	index := slices.Index(m.keys, key)
	if index == -1 {
		return false
	}
	m.keys = slices.Delete(m.keys, index, index+1)
	m.values = slices.Delete(m.values, index, index+1)
	return true
}

// DeleteFunc deletes any key/value pairs from the map for which del returns true.
//
// Does nothing if the map is nil.
//
// Panics if called during an iterator ([Map.All], [Map.Keys], [Map.Values]).
func (m *Map[K, V]) DeleteFunc(del func(k K, v V) bool) int {
	if m == nil {
		return 0
	}
	if m.iters != 0 {
		panic("must not delete from map while it is being iterated")
	}
	m.iters++
	defer func() { m.iters-- }()
	// Implementation is very much based off of Go's slices.DeleteFunc
	i := m.IndexFunc(del)
	if i == -1 {
		return 0
	}
	// Don't start copying elements until we find one to delete.
	for j := i + 1; j < len(m.keys); j++ {
		if k, v := m.keys[j], m.values[j]; !del(k, v) {
			m.keys[i] = k
			m.values[i] = v
			i++
		}
	}
	deletedCount := len(m.keys) - i
	// zero/nil out the obsolete elements, for GC
	clear(m.keys[i:])
	clear(m.values[i:])
	m.keys = m.keys[:i]
	m.values = m.values[:i]
	return deletedCount
}

// IndexFunc returns the first occurrence of key in m, or -1 if not present.
func (m *Map[K, V]) Index(key K) int {
	if m == nil {
		return -1
	}
	return slices.Index(m.keys, key)
}

// IndexFunc returns the first index i satisfying f(keys[i], values[i]), or -1 if none do.
func (m *Map[K, V]) IndexFunc(f func(k K, v V) bool) int {
	if m == nil {
		return -1
	}
	for i := range m.keys {
		if f(m.keys[i], m.values[i]) {
			return i
		}
	}
	return -1
}

// Clear deletes all entries in the map.
//
// Does nothing if map is nil.
//
// Panics if called during an iterator ([Map.All], [Map.Keys], [Map.Values]).
func (m *Map[K, V]) Clear() {
	if m == nil {
		return
	}
	if m.iters != 0 {
		panic("must not clear ordered map while it is being iterated")
	}
	clear(m.keys)
	clear(m.values)
	m.keys = m.keys[:0]
	m.values = m.values[:0]
}

// Clone returns a shallow copy of the map.
func (m *Map[K, V]) Clone() *Map[K, V] {
	if m == nil {
		return nil
	}
	return &Map[K, V]{
		keys:   slices.Clone(m.keys),
		values: slices.Clone(m.values),
	}
}

// All iterates over all key-value pairs.
//
// Returns a noop iterator if map is nil.
func (m *Map[K, V]) All() iter.Seq2[K, V] {
	return func(yield func(K, V) bool) {
		if m == nil {
			return
		}
		m.iters++
		defer func() { m.iters-- }()
		for i, k := range m.keys {
			if !yield(k, m.values[i]) {
				return
			}
		}
	}
}

// All iterates over all keys.
//
// Returns a noop iterator if map is nil.
func (m *Map[K, V]) Keys() iter.Seq[K] {
	return func(yield func(K) bool) {
		if m == nil {
			return
		}
		m.iters++
		defer func() { m.iters-- }()
		for i := range m.keys {
			// always reference by index, in case slice was replaced by Map.Set
			if !yield(m.keys[i]) {
				return
			}
		}
	}
}

// All iterates over all values.
//
// Returns a noop iterator if map is nil.
func (m *Map[K, V]) Values() iter.Seq[V] {
	return func(yield func(V) bool) {
		if m == nil {
			return
		}
		m.iters++
		defer func() { m.iters-- }()
		for i := range m.values {
			// always reference by index, in case slice was replaced by Map.Set
			if !yield(m.values[i]) {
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

	allowDuplicates, _ := json.GetOption(dec.Options(), jsontext.AllowDuplicateNames)
	unchecked := m != nil && m.Len() == 0 && !allowDuplicates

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
		if unchecked {
			// encoding/json ensures we don't get duplicate keys
			m.appendUnchecked(key, value)
		} else {
			m.Set(key, value)
		}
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
//
// The decoding (including merge keys, duplicate keys, and null values)
// is delegated to go-yaml's regular Go map decoding, so the behavior is
// the same as for a Go map. Merged keys are placed at the position of
// the merge key (<<).
func (m *Map[K, V]) UnmarshalYAML(data *yaml.Node) error {
	if data.Kind != yaml.MappingNode {
		return fmt.Errorf("cannot unmarshal YAML %s into Go %T", data.ShortTag(), m)
	}
	// prefill with existing entries, as go-yaml doesn't overwrite
	// existing entries with null for non-nullable value types
	values := make(map[K]V, m.Len()+len(data.Content)/2)
	for i, k := range m.keys {
		values[k] = m.values[i]
	}
	if err := data.Decode(&values); err != nil {
		return err
	}
	for _, k := range appendKeysToSet[K](nil, data) {
		m.Set(k, values[k])
	}
	return nil
}

// appendKeysToSet appends the keys of a mapping node in the order they appear,
// including keys from merge keys (<<) at the position of the merge key.
// Keys may appear multiple times.
//
// Must only be called after the node has successfully been decoded into a map[K]V,
// as decoding errors and invalid merge values are ignored.
func appendKeysToSet[K any](keys []K, node *yaml.Node) []K {
	switch node.Kind {
	case yaml.AliasNode:
		return appendKeysToSet(keys, node.Alias)
	case yaml.SequenceNode:
		// sequence of merge sources
		for _, item := range node.Content {
			keys = appendKeysToSet(keys, item)
		}
		return keys
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		keyNode := node.Content[i]
		if isYAMLMergeKey(keyNode) {
			keys = appendKeysToSet(keys, node.Content[i+1])
			continue
		}
		var key K
		_ = keyNode.Decode(&key) // can't error, as the node has already been decoded
		keys = append(keys, key)
	}
	return keys
}

// isYAMLMergeKey has the same logic as go-yaml's isMerge.
func isYAMLMergeKey(node *yaml.Node) bool {
	return node.Kind == yaml.ScalarNode && node.Value == "<<" &&
		(node.Tag == "" || node.Tag == "!" || node.Tag == "!!merge" || node.Tag == "tag:yaml.org,2002:merge")
}

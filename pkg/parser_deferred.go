package pkg

import (
	"cmp"
	"slices"
)

// deferredTaskKind is what a [deferredTask] does.
//
// Tasks on the same path run in the order of this enum.
type deferredTaskKind uint8

const (
	// Removes hidden properties from the const and default values that were
	// read from the values file using the "# @schema default" and
	// "# @schema const" shorthands.
	taskStripHiddenValues deferredTaskKind = iota
	// Removes the properties that are annotated with "# @schema hidden".
	taskRemoveHidden
	// Removes all properties if the schema is annotated with
	// "# @schema skipProperties".
	taskSkipProperties
	// Merges all properties into additionalProperties if the schema is
	// annotated with "# @schema mergeProperties".
	taskMergeProperties
)

// deferredTask is an annotation that must run after all values files are
// merged, as it applies to that key in all of the values files.
type deferredTask struct {
	kind deferredTaskKind
	// Path in the generated schema.
	ptr Ptr
}

// deferTask adds a task to run in [parser.Finish].
func (p *parser) deferTask(kind deferredTaskKind, ptr Ptr) {
	// Cloned, as [Ptr.Prop] may share the backing array with sibling paths
	p.tasks = append(p.tasks, deferredTask{kind: kind, ptr: slices.Clone(ptr)})
}

// runDeferredTasks runs and then clears the deferred tasks, resolving their
// paths from the given root schema.
func (p *parser) runDeferredTasks(root *Schema) {
	slices.SortFunc(p.tasks, compareDeferredTasks)
	p.tasks = slices.CompactFunc(p.tasks, deferredTask.Equal)
	for _, task := range p.tasks {
		if schema := task.ptr.ResolveExact(root); schema != nil {
			task.run(schema)
		}
	}
	p.tasks = nil
}

// compareDeferredTasks is used when sorting the tasks in the order they must run
func compareDeferredTasks(a, b deferredTask) int {
	return cmp.Or(
		// "strip hidden values" task must run first
		cmp.Compare(a.kind.phase(), b.kind.phase()),
		// deepest path first
		cmp.Compare(len(b.ptr), len(a.ptr)),
		slices.Compare(a.ptr, b.ptr),
		// lastly, sort by kind
		cmp.Compare(a.kind, b.kind),
	)
}

// phase returns 0 for the tasks that must run before all others.
func (k deferredTaskKind) phase() int {
	if k == taskStripHiddenValues {
		return 0
	}
	return 1
}

func (t deferredTask) Equal(other deferredTask) bool {
	return t.kind == other.kind && t.ptr.Equals(other.ptr)
}

func (t deferredTask) run(schema *Schema) {
	switch t.kind {
	case taskStripHiddenValues:
		t.stripHiddenValues(schema)
	case taskRemoveHidden:
		t.removeHidden(schema)
	case taskSkipProperties:
		t.skipProperties(schema)
	case taskMergeProperties:
		t.mergeProperties(schema)
	}
}

// stripHiddenValues removes hidden properties from const and default
// values that came from the shorthands, using the hidden annotations from
// all values files.
//
// A const or default value written in the annotation is left as-is.
func (deferredTask) stripHiddenValues(schema *Schema) {
	if schema.DefaultShorthand {
		stripHiddenValuesRec(schema.Default, schema)
	}
	if schema.ConstShorthand {
		stripHiddenValuesRec(schema.Const, schema)
	}
}

func stripHiddenValuesRec(value any, schema *Schema) {
	if schema == nil {
		return
	}
	switch value := value.(type) {
	case map[string]any:
		for key, child := range value {
			prop := schema.Properties.Get(key)
			if prop != nil && isTrue(prop.Hidden) {
				delete(value, key)
				continue
			}
			stripHiddenValuesRec(child, prop)
		}
	case []any:
		for _, item := range value {
			stripHiddenValuesRec(item, schema.Items)
		}
	}
}

func (deferredTask) removeHidden(schema *Schema) {
	var hidden []string
	for name, prop := range schema.Properties.All() {
		if prop != nil && isTrue(prop.Hidden) {
			hidden = append(hidden, name)
		}
	}
	for _, name := range hidden {
		schema.Properties.Delete(name)
		if i := slices.Index(schema.Required, name); i != -1 {
			schema.Required = slices.Delete(schema.Required, i, i+1)
		}
	}
}

func (deferredTask) skipProperties(schema *Schema) {
	if isTrue(schema.SkipProperties) && schema.Type.IsObject() {
		schema.Properties = nil
	}
}

func (deferredTask) mergeProperties(schema *Schema) {
	if !isTrue(schema.MergeProperties) || schema.Properties.Len() == 0 {
		return
	}
	var result *Schema
	for _, prop := range schema.Properties.All() {
		result = mergeSchemas(result, prop)
	}
	schema.AdditionalProperties = result
	schema.Properties = nil
}

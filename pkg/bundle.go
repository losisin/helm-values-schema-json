package pkg

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/losisin/helm-values-schema-json/v3/internal/omap"
)

// BundleOptions holds the settings for [Bundle].
type BundleOptions struct {
	// OutputPath is only used to change absolute paths
	// into relative paths in a solely cosmetic way.
	OutputPath string
	// BundleRoot is the directory that local file references are resolved
	// against and restricted to.
	// Defaults to the current working directory when empty.
	BundleRoot string
	// WithoutIDs removes all IDs using [BundleRemoveIDs].
	WithoutIDs bool
	// K8sSchemaURL and K8sSchemaVersion expand "$ref: $k8s/..." aliases
	// in the loaded schemas.
	K8sSchemaURL     string
	K8sSchemaVersion string
	// HTTPCache is used for schemas downloaded over HTTP, and can be shared
	// between multiple calls, e.g by using [NewDefaultHTTPCache].
	HTTPCache HTTPCache
	// CacheMinDuration is passed through to [HTTPLoader.MinCacheDuration].
	CacheMinDuration time.Duration
}

// Bundle will use default loader settings to bundle all $ref into $defs
// using [BundleSchema] and optionally remove any IDs using [BundleRemoveIDs].
//
// This function will update the schema in-place.
func Bundle(ctx context.Context, schema *Schema, opts BundleOptions) error {
	absOutputDir, err := filepath.Abs(filepath.Dir(filepath.FromSlash(opts.OutputPath)))
	if err != nil {
		return fmt.Errorf("output %s: get absolute path: %w", opts.OutputPath, err)
	}

	bundleRootAbs, err := filepath.Abs(cmp.Or(filepath.FromSlash(opts.BundleRoot), "."))
	if err != nil {
		return fmt.Errorf("bundle root %s: get absolute path: %w", opts.BundleRoot, err)
	}
	root, err := os.OpenRoot(bundleRootAbs)
	if err != nil {
		return fmt.Errorf("bundle root %s: %w", opts.BundleRoot, err)
	}
	defer closeIgnoreError(root)

	loader := k8sAliasLoader{
		inner:       NewDefaultLoader(http.DefaultClient, (*RootFS)(root), bundleRootAbs, opts.HTTPCache, opts.CacheMinDuration),
		urlTemplate: opts.K8sSchemaURL,
		version:     opts.K8sSchemaVersion,
	}
	return bundleWithLoader(ctx, loader, schema, absOutputDir, opts.WithoutIDs)
}

// k8sAliasLoader wraps a Loader and expands any "$ref: $k8s/..." aliases in
// each loaded schema. This ensures external schema files that reference k8s
// schemas via the "$k8s/" alias have those references expanded before bundling.
type k8sAliasLoader struct {
	inner       Loader
	urlTemplate string
	version     string
}

func (l k8sAliasLoader) Load(ctx context.Context, ref *url.URL) (*Schema, error) {
	schema, err := l.inner.Load(ctx, ref)
	if err != nil || schema == nil {
		return schema, err
	}
	if err := updateRefK8sAlias(schema, l.urlTemplate, l.version); err != nil {
		return nil, err
	}
	return schema, nil
}

func bundleWithLoader(ctx context.Context, loader Loader, schema *Schema, absOutputDir string, withoutIDs bool) error {
	if err := BundleSchema(ctx, loader, schema, absOutputDir); err != nil {
		return fmt.Errorf("bundle schemas: %w", err)
	}

	if withoutIDs {
		if err := BundleRemoveIDs(schema); err != nil {
			return fmt.Errorf("remove bundled $id: %w", err)
		}
	}

	// Cleanup unused $defs after all other bundling tasks
	RemoveUnusedDefs(schema)
	return nil
}

// BundleStripSchemas removes "$schema" from subschemas, depending on the config.
//
// Nested "$schema" can only end up in the subschemas after bundling,
// and some implementations, such as CUE's JSON Schema importer,
// fail to parse them.
//
// This function will update the schema in-place.
func BundleStripSchemas(schema *Schema, mode BundleStripSchema) {
	if schema == nil || mode == BundleStripSchemaKeep {
		return
	}
	for _, subSchema := range schema.Subschemas {
		stripSchemasRec(schema.Schema, subSchema, mode)
	}
}

// stripSchemasRec removes "$schema" from the schema and its subschemas,
// where dialect is the "$schema" of the enclosing schema resource.
func stripSchemasRec(dialect string, schema *Schema, mode BundleStripSchema) {
	if schema.Schema != "" {
		if mode == BundleStripSchemaDrop ||
			schema.ID == "" ||
			sameSchemaDialect(dialect, schema.Schema) {
			schema.Schema = ""
		} else {
			dialect = schema.Schema
		}
	}
	for _, subSchema := range schema.Subschemas {
		stripSchemasRec(dialect, subSchema, mode)
	}
}

// sameSchemaDialect reports whether the two "$schema" URIs refer to the same dialect,
// ignoring differences in http/https and an empty "#" fragment.
//
// For example, these two are considered the same:
//
//	http://json-schema.org/draft-07/schema#
//	https://json-schema.org/draft-07/schema
func sameSchemaDialect(a, b string) bool {
	return normalizeSchemaDialect(a) == normalizeSchemaDialect(b)
}

func normalizeSchemaDialect(s string) string {
	s = strings.TrimSuffix(s, "#")
	if rest, ok := strings.CutPrefix(s, "https://"); ok {
		return rest
	}
	return strings.TrimPrefix(s, "http://")
}

// BundleSchema will use the [Loader] to load any "$ref" references and
// store them in "$defs".
//
// This function will update the schema in-place.
//
// The basePathForIDs is an absolute path used to change the resulting
// $ref & $id absolute paths of bundled local files to relative paths.
// It is only used cosmetically and has no impact of how files are loaded.
func BundleSchema(ctx context.Context, loader Loader, schema *Schema, basePathForIDs string) error {
	if loader == nil {
		return fmt.Errorf("nil loader")
	}
	if schema == nil {
		return fmt.Errorf("nil schema")
	}
	return bundleSchemaRec(ctx, nil, loader, schema, schema, basePathForIDs)
}

func bundleSchemaRec(ctx context.Context, ptr Ptr, loader Loader, root, schema *Schema, basePathForIDs string) error {
	for path, subSchema := range schema.Subschemas {
		ptr := ptr.AddSmall(path)
		if err := bundleSchemaRec(ctx, ptr, loader, root, subSchema, basePathForIDs); err != nil {
			return err
		}
	}

	if schema.Ref == "" || strings.HasPrefix(schema.Ref, "#") {
		// Nothing to bundle
		return nil
	}
	for def := range root.Defs.Values() {
		if def.ID == trimFragment(schema.Ref) {
			// Already bundled
			return nil
		}
	}
	if schema.ID != "" {
		ctx = ContextWithLoaderReferrer(ctx, schema.ID)
	}
	ref, err := schema.ParseRef()
	if err != nil {
		return fmt.Errorf("%s: %w", ptr.Prop("$ref"), err)
	}

	// Make sure schema $ref corresponds with the corrected path
	//
	// It's fine to modify the $ref here, as it is not used any more times
	// after this. So changing it is solely a cosmetic change.
	schema.Ref = refRelativeToBasePath(ref, basePathForIDs).String()

	loaded, err := Load(ctx, loader, ref, basePathForIDs)
	if err != nil {
		return fmt.Errorf("%s: %w", ptr.Prop("$ref"), err)
	}
	if loaded == nil {
		return nil
	}
	if root.Defs == nil {
		root.Defs = omap.New[string, *Schema](loaded.Defs.Len() + loaded.Definitions.Len())
	}

	if newRef, ok := refRelativeToNearestID(ParsePtr(ref.Fragment), loaded); ok {
		schema.Ref = newRef
	}

	// Copy over $defs
	moved := moveDefToRoot(root, &loaded.Defs, nil)
	moved = moveDefToRoot(root, &loaded.Definitions, moved)

	// Add the value itself
	root.Defs.Set(generateBundledName(loaded.ID, root.Defs), loaded)

	if err := bundleSchemaRec(ctx, ptr, loader, root, loaded, basePathForIDs); err != nil {
		return err
	}

	// The moved defs are no longer reachable from the loaded schema, and
	// may not be reached by any ongoing iteration of the root $defs either.
	for _, name := range moved {
		if err := bundleSchemaRec(ctx, Ptr{"$defs", name}, loader, root, root.Defs.Get(name), basePathForIDs); err != nil {
			return err
		}
	}
	return nil
}

// refRelativeToNearestID takes in a [Ptr], tries to resolve it on the target schema,
// and outputs a $ref that points to the same target but from the nearest subschema
// that has an $id.
//
// Example:
//
//	refRelativeToNearestID(ParsePtr("foo.json#/definitions/bar/items"), &Schema{...})
//	// (where "/definitions/bar" has "$id": "hello")
//	// => "hello#/items"
func refRelativeToNearestID(ptr Ptr, loaded *Schema) (string, bool) {
	matches := ptr.Resolve(loaded)

	var newRootUsingID *Schema
	var suffix Ptr
	for _, match := range matches {
		if match.Schema.ID != "" {
			newRootUsingID = match.Schema
			// ignoring "ok" return because we already used this ptr when resolving
			// the matches, so it's guaranteed that [ptr] starts with
			suffix = ptr[len(match.Ptr):]
		}
	}

	if newRootUsingID == nil {
		return "", false
	}

	if len(suffix) == 0 {
		return newRootUsingID.ID, true
	}
	return fmt.Sprintf("%s#%s", newRootUsingID.ID, suffix), true
}

func refRelativeToBasePath(ref *url.URL, basePathForIDs string) *url.URL {
	refFile, err := ParseRefFileURLAllowAbs(ref)
	pathFromSlash := filepath.FromSlash(refFile.Path)
	if err != nil || refFile.Path == "" || !filepath.IsAbs(pathFromSlash) {
		return ref
	}
	rel, err := filepath.Rel(basePathForIDs, pathFromSlash)
	if err != nil {
		return ref
	}
	return &url.URL{
		Path:     filepath.ToSlash(filepath.Clean(rel)),
		Fragment: ref.Fragment,
	}
}

// moveDefToRoot moves all defs that have an $id into the root $defs,
// and appends the names they got in the root $defs to the moved slice.
func moveDefToRoot(root *Schema, defs **omap.Map[string, *Schema], moved []string) []string {
	(*defs).DeleteFunc(func(key string, def *Schema) bool {
		if def.ID == "" {
			// Only move items that are referenced by $id.
			return false
		}
		name := generateBundledName(def.ID, root.Defs)
		root.Defs.Set(name, def)
		moved = append(moved, name)
		return true
	})
	if (*defs).Len() == 0 {
		*defs = nil
	}
	return moved
}

func generateBundledName(id string, defs *omap.Map[string, *Schema]) string {
	if id == "" {
		return ""
	}
	for name, def := range defs.All() {
		if def.ID == id {
			return name
		}
	}
	baseName := path.Base(id)
	name := baseName
	i := 1
	for defs.Has(name) {
		i++
		name = fmt.Sprintf("%s_%d", baseName, i)
	}
	return name
}

// BundleRemoveIDs removes "$id" references to "$defs" and updates the "$ref"
// to point to the "$defs" elements directly inside the same document.
// This is non-standard behavior, but helps adding compatibility with
// non-compliant implementations such as the JSON & YAML language servers
// found in Visual Studio Code: https://github.com/microsoft/vscode-json-languageservice/issues/224
//
// For example, before:
//
//	{
//	  "$schema": "https://json-schema.org/draft/2020-12/schema",
//	  "properties": {
//	    "foo": {
//	      "$ref": "https://example.com/schema.json",
//	    }
//	  },
//	  "$defs": {
//	    "values.schema.json": {
//	      "$id": "https://example.com/schema.json"
//	    }
//	  }
//	}
//
// After:
//
//	{
//	  "$schema": "https://json-schema.org/draft/2020-12/schema",
//	  "properties": {
//	    "foo": {
//	      "$ref": "#/$defs/values.schema.json",
//	    }
//	  },
//	  "$defs": {
//	    "values.schema.json": {
//	    }
//	  }
//	}
//
// This function will update the schema in-place.
func BundleRemoveIDs(schema *Schema) error {
	if schema == nil {
		return fmt.Errorf("nil schema")
	}
	if err := bundleChangeRefsRec(nil, nil, schema, schema); err != nil {
		return err
	}
	for def := range schema.Defs.Values() {
		def.ID = ""
	}
	return nil
}

func bundleChangeRefsRec(parentDefPtr, ptr Ptr, root, schema *Schema) error {
	if schema.ID != "" {
		parentDefPtr = ptr
	}

	for subPath, subSchema := range schema.Subschemas {
		if err := bundleChangeRefsRec(parentDefPtr, ptr.AddSmall(subPath), root, subSchema); err != nil {
			return err
		}
	}

	if schema.Ref == "" || strings.HasPrefix(schema.Ref, "#") {
		if schema.Ref != "" && len(parentDefPtr) > 0 {
			// Update inline refs
			schema.Ref = fmt.Sprintf("#%s%s", parentDefPtr, strings.TrimPrefix(schema.Ref, "#"))
		}

		return nil
	}

	ref, err := url.Parse(schema.Ref)
	if err != nil {
		return fmt.Errorf("%s: parse $ref as URL: %w", ptr.Prop("$ref"), err)
	}

	name, ok := findDefNameByRef(root.Defs, ref)
	if !ok {
		return fmt.Errorf("%s: no $defs found that matches $ref=%q", ptr.Prop("$ref"), ref.Redacted())
	}

	if ref.Fragment != "" {
		schema.Ref = fmt.Sprintf("#%s/%s", Ptr{"$defs", name}, strings.TrimPrefix(ref.Fragment, "/"))
	} else {
		schema.Ref = fmt.Sprintf("#%s", Ptr{"$defs", name})
	}

	return nil
}

func findDefNameByRef(defs *omap.Map[string, *Schema], ref *url.URL) (string, bool) {
	for name, def := range defs.All() {
		if def.ID == trimFragmentURL(ref) {
			return name, true
		}
	}
	return "", false
}

// RemoveUnusedDefs will try clean up all unused $defs to reduce the size of the
// final bundled schema.
//
// A definition is used if it is referenced from outside of any definitions,
// or from within another used definition.
func RemoveUnusedDefs(schema *Schema) {
	u := defUsage{root: schema, used: map[*Schema]struct{}{}}
	u.walk(nil, schema)
	// Schemas never walked are inside unused definitions, which are removed
	// entirely, so only the walked def holders need to be cleaned up.
	for _, s := range u.schemasWithDefs {
		s.Defs = removeUnusedDefs(s.Defs, u.used)
		s.Definitions = removeUnusedDefs(s.Definitions, u.used)
	}
}

func removeUnusedDefs(defs *omap.Map[string, *Schema], used map[*Schema]struct{}) *omap.Map[string, *Schema] {
	defs.DeleteFunc(func(name string, def *Schema) bool {
		_, isUsed := used[def]
		return !isUsed
	})
	if defs.Len() == 0 {
		return nil
	}
	return defs
}

type defUsage struct {
	root            *Schema
	used            map[*Schema]struct{}
	schemasWithDefs []*Schema
}

// walk marks the definitions referenced by the schema and its subschemas.
// The scope is the nearest schema with an $id (or the root), which is what
// inline "#/..." refs are resolved against.
func (u *defUsage) walk(scope, schema *Schema) {
	if scope == nil || schema.ID != "" {
		scope = schema
	}
	if schema.Defs != nil || schema.Definitions != nil {
		u.schemasWithDefs = append(u.schemasWithDefs, schema)
	}

	for path, sub := range schema.Subschemas {
		if !isDefSmallPtr(path) {
			u.walk(scope, sub)
		}
	}

	if schema.Ref == "" {
		return
	}

	if strings.HasPrefix(schema.Ref, "#/") {
		u.markPath(scope, ParsePtr(schema.Ref))
		return
	}

	ref, err := url.Parse(schema.Ref)
	if err != nil {
		return
	}

	if name, ok := findDefNameByRef(u.root.Defs, ref); ok {
		def := u.root.Defs.Get(name)
		u.markUsed(nil, def)
		if strings.HasPrefix(ref.Fragment, "/") {
			u.markPath(def, ParsePtr(ref.Fragment))
		}
	}
}

// markPath marks all definitions along the pointer resolved from base,
// e.g "#/$defs/foo.json/definitions/bar" marks both foo.json and bar.
func (u *defUsage) markPath(base *Schema, ptr Ptr) {
	matches := ptr.Resolve(base)
	scope := base
	for i := 1; i < len(matches); i++ {
		if matches[i].Schema.ID != "" {
			scope = matches[i].Schema
		}
		step := matches[i].Ptr[len(matches[i-1].Ptr):]
		if isDefPtr(step) {
			u.markUsed(scope, matches[i].Schema)
		}
	}
}

// markUsed marks the definition as used, and then walks it to mark the
// definitions it references. Definitions already marked are skipped, which
// also stops cyclic references.
func (u *defUsage) markUsed(scope, def *Schema) {
	if _, ok := u.used[def]; ok {
		return
	}
	u.used[def] = struct{}{}
	u.walk(scope, def)
}

// isDefPtr reports whether the pointer is exactly a single
// "$defs" or "definitions" entry, e.g "/$defs/foo.json"
func isDefPtr(ptr Ptr) bool {
	return len(ptr) == 2 && (ptr[0] == "$defs" || ptr[0] == "definitions")
}

// isDefPtr reports whether the pointer is exactly a single
// "$defs" or "definitions" entry, e.g "/$defs/foo.json"
func isDefSmallPtr(ptr SmallPtr) bool {
	return ptr.kind != smallPtrKeyword && (ptr.keyword == "$defs" || ptr.keyword == "definitions")
}

func trimFragment(ref string) string {
	refURL, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	return trimFragmentURL(refURL)
}

func trimFragmentURL(ref *url.URL) string {
	refClone := *ref
	refClone.Fragment = ""
	return refClone.String()
}

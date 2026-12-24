package pkg

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/losisin/helm-values-schema-json/v3/internal/clilog"
	"github.com/losisin/helm-values-schema-json/v3/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenerateJsonSchema(t *testing.T) {
	repoRootAbs, err := filepath.Abs("..")
	require.NoError(t, err)

	tests := []struct {
		name               string
		config             *Config
		templateSchemaFile string
	}{
		{
			name: "full json schema",
			config: &Config{
				Values: []string{
					"../testdata/full.yaml",
					"../testdata/empty.yaml",
				},
				Output:   "../testdata/output.json",
				Draft:    2020,
				Indent:   2,
				Nullable: NullableAuto,
				SchemaRoot: SchemaRoot{
					ID:                   "https://example.com/schema",
					Ref:                  "schema/product.json",
					Title:                "Helm Values Schema",
					Description:          "Schema for Helm values",
					AdditionalProperties: new(true),
				},
			},
			templateSchemaFile: "../testdata/full.schema.json",
		},
		{
			name: "noAdditionalProperties",
			config: &Config{
				Draft:                  2020,
				Indent:                 2,
				NoAdditionalProperties: true,
				Nullable:               NullableAuto,
				Values: []string{
					"../testdata/noAdditionalProperties.yaml",
				},
				Output: "../testdata/output1.json",
			},
			templateSchemaFile: "../testdata/noAdditionalProperties.schema.json",
		},
		{
			name: "YAML merge keys and aliases",
			config: &Config{
				Draft:                  2020,
				Indent:                 2,
				NoAdditionalProperties: true,
				Nullable:               NullableAuto,
				Values: []string{
					"../testdata/merge-keys.yaml",
				},
				Output: "../testdata/merge-keys_output.json",
			},
			templateSchemaFile: "../testdata/merge-keys.schema.json",
		},

		{
			name: "k8s ref alias",
			config: &Config{
				Draft:            2020,
				Indent:           2,
				K8sSchemaURL:     "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/master/{{ .K8sSchemaVersion }}/",
				K8sSchemaVersion: "v1.33.1",
				Nullable:         NullableAuto,
				Values: []string{
					"../testdata/k8sRef.yaml",
				},
				Output: "../testdata/k8sRef_output.json",
			},
			templateSchemaFile: "../testdata/k8sRef.schema.json",
		},

		{
			name: "ref draft 7",
			config: &Config{
				Draft:    7,
				Indent:   2,
				Nullable: NullableAuto,
				Values: []string{
					"../testdata/ref.yaml",
				},
				Output: "../testdata/ref-draft7_output.json",
			},
			templateSchemaFile: "../testdata/ref-draft7.schema.json",
		},
		{
			name: "ref draft 2020",
			config: &Config{
				Draft:    2020,
				Indent:   2,
				Nullable: NullableAuto,
				Values: []string{
					"../testdata/ref.yaml",
				},
				Output: "../testdata/ref-draft2020_output.json",
			},
			templateSchemaFile: "../testdata/ref-draft2020.schema.json",
		},

		{
			// A $ref node with noAdditionalProperties must be closed with
			// unevaluatedProperties (not additionalProperties) at draft 2019+, while
			// nested plain-object nodes still get additionalProperties:false.
			// https://github.com/losisin/helm-values-schema-json/issues/317
			name: "ref draft 2020 noAdditionalProperties",
			config: &Config{
				Draft:                  2020,
				Indent:                 2,
				NoAdditionalProperties: true,
				Nullable:               NullableAuto,
				Values: []string{
					"../testdata/ref.yaml",
				},
				Output: "../testdata/ref-draft2020-noadditional_output.json",
			},
			templateSchemaFile: "../testdata/ref-draft2020-noadditional.schema.json",
		},
		{
			// The schema root carries a $ref too when --schema-root.ref is used, so it
			// must be closed with unevaluatedProperties for the same reason, and must
			// still get the injected "global" property.
			// https://github.com/losisin/helm-values-schema-json/issues/317
			name: "root ref draft 2020 noAdditionalProperties",
			config: &Config{
				Draft:                  2020,
				Indent:                 2,
				NoAdditionalProperties: true,
				Nullable:               NullableAuto,
				Values: []string{
					"../testdata/ref.yaml",
				},
				SchemaRoot: SchemaRoot{
					Ref: "schema/product.json",
				},
				Output: "../testdata/root-ref-draft2020-noadditional_output.json",
			},
			templateSchemaFile: "../testdata/root-ref-draft2020-noadditional.schema.json",
		},

		{
			name: "bundle/simple",
			config: &Config{
				Draft:      2020,
				Indent:     2,
				Bundle:     true,
				BundleRoot: "../",
				Nullable:   NullableAuto,
				Values: []string{
					"../testdata/bundle/simple.yaml",
				},
				Output: "../testdata/bundle/simple_output.json",
			},
			templateSchemaFile: "../testdata/bundle/simple.schema.json",
		},
		{
			name: "bundle/simple-disabled",
			config: &Config{
				Draft:    2020,
				Indent:   2,
				Bundle:   false,
				Nullable: NullableAuto,
				Values: []string{
					"../testdata/bundle/simple.yaml",
				},
				Output: "../testdata/bundle/simple-disabled_output.json",
			},
			templateSchemaFile: "../testdata/bundle/simple-disabled.schema.json",
		},
		{
			name: "bundle/without-id",
			config: &Config{
				Draft:           2020,
				Indent:          2,
				Bundle:          true,
				BundleWithoutID: true,
				BundleRoot:      "../",
				Nullable:        NullableAuto,
				Values: []string{
					"../testdata/bundle/simple.yaml",
				},
				Output: "../testdata/bundle_output.json",
			},
			templateSchemaFile: "../testdata/bundle/simple-without-id.schema.json",
		},
		{
			name: "bundle/nested",
			config: &Config{
				Draft:      2020,
				Indent:     2,
				Bundle:     true,
				BundleRoot: "..",
				Nullable:   NullableAuto,
				Values: []string{
					"../testdata/bundle/nested.yaml",
				},
				Output: "../testdata/bundle/nested_output.json",
			},
			templateSchemaFile: "../testdata/bundle/nested.schema.json",
		},
		{
			name: "bundle/nested-without-id",
			config: &Config{
				Draft:           2020,
				Indent:          2,
				Bundle:          true,
				BundleWithoutID: true,
				BundleRoot:      "..",
				Nullable:        NullableAuto,
				Values: []string{
					"../testdata/bundle/nested.yaml",
				},
				Output: "../testdata/bundle/nested-without-id_output.json",
			},
			templateSchemaFile: "../testdata/bundle/nested-without-id.schema.json",
		},
		{
			name: "bundle/fragment",
			config: &Config{
				Draft:      2020,
				Indent:     2,
				Bundle:     true,
				BundleRoot: "..",
				Nullable:   NullableAuto,
				Values: []string{
					"../testdata/bundle/fragment.yaml",
				},
				Output: "../testdata/bundle/fragment_output.json",
			},
			templateSchemaFile: "../testdata/bundle/fragment.schema.json",
		},
		{
			name: "bundle/fragment-without-id",
			config: &Config{
				Draft:           2020,
				Indent:          2,
				Bundle:          true,
				BundleWithoutID: true,
				BundleRoot:      "..",
				Nullable:        NullableAuto,
				Values: []string{
					"../testdata/bundle/fragment.yaml",
				},
				Output: "../testdata/bundle/fragment-without-id_output.json",
			},
			templateSchemaFile: "../testdata/bundle/fragment-without-id.schema.json",
		},
		{
			name: "bundle/namecollision",
			config: &Config{
				Draft:      2020,
				Indent:     2,
				Bundle:     true,
				BundleRoot: "..",
				Nullable:   NullableAuto,
				Values: []string{
					"../testdata/bundle/namecollision.yaml",
				},
				Output: "../testdata/bundle/namecollision_output.json",
			},
			templateSchemaFile: "../testdata/bundle/namecollision.schema.json",
		},
		{
			name: "bundle/yaml",
			config: &Config{
				Draft:      2020,
				Indent:     2,
				Bundle:     true,
				BundleRoot: "..",
				Nullable:   NullableAuto,
				Values: []string{
					"../testdata/bundle/yaml.yaml",
				},
				Output: "../testdata/bundle/yaml_output.json",
			},
			templateSchemaFile: "../testdata/bundle/yaml.schema.json",
		},
		{
			// https://github.com/losisin/helm-values-schema-json/issues/159
			name: "bundle/root-ref",
			config: &Config{
				Draft:      2020,
				Indent:     2,
				Bundle:     true,
				BundleRoot: "..",
				SchemaRoot: SchemaRoot{
					// Should be relative to CWD, which is this ./pkg dir
					Ref: "../testdata/bundle/simple-subschema.schema.json",
				},
				Nullable: NullableAuto,
				Values: []string{
					"../testdata/bundle/simple.yaml",
				},
				Output: "../testdata/bundle/simple-root-ref_output.json",
			},
			templateSchemaFile: "../testdata/bundle/simple-root-ref.schema.json",
		},
		{
			// The whole point of the exercise: --schema-root.ref bundled into $defs, with
			// noAdditionalProperties. The root is closed with unevaluatedProperties so it
			// accepts what the $ref contributes, and the bundled $defs entry is left open
			// so it does not reject the root's own properties. Both are needed for
			// "helm template" to accept either side's values.
			// https://github.com/losisin/helm-values-schema-json/issues/317
			// https://github.com/losisin/helm-values-schema-json/issues/324
			name: "bundle/root-ref-noAdditionalProperties",
			config: &Config{
				Draft:                  2020,
				Indent:                 2,
				Bundle:                 true,
				BundleRoot:             "..",
				NoAdditionalProperties: true,
				SchemaRoot: SchemaRoot{
					// Should be relative to CWD, which is this ./pkg dir
					Ref: "../testdata/bundle/root-ref-subschema.schema.json",
				},
				Nullable: NullableAuto,
				Values: []string{
					"../testdata/bundle/root-ref-noadditional.yaml",
				},
				Output: "../testdata/bundle/root-ref-noadditional_output.json",
			},
			templateSchemaFile: "../testdata/bundle/root-ref-noadditional.schema.json",
		},
		{
			// https://github.com/losisin/helm-values-schema-json/issues/286
			name: "bundle/root-ref-draft7",
			config: &Config{
				Draft:      7,
				Indent:     2,
				Bundle:     true,
				BundleRoot: "..",
				SchemaRoot: SchemaRoot{
					// Should be relative to CWD, which is this ./pkg dir
					Ref: "../testdata/bundle/simple-subschema.schema.json",
				},
				Nullable: NullableAuto,
				Values: []string{
					"../testdata/bundle/simple.yaml",
				},
				Output: "../testdata/bundle/simple-root-ref-draft7_output.json",
			},
			templateSchemaFile: "../testdata/bundle/simple-root-ref-draft7.schema.json",
		},
		{
			name: "bundle/absolute path",
			config: &Config{
				Draft:      2020,
				Indent:     2,
				Bundle:     true,
				BundleRoot: repoRootAbs,
				Nullable:   NullableAuto,
				Values: []string{
					"../testdata/bundle/simple.yaml",
				},
				Output: "../testdata/bundle/simple-abs_output.json",
			},
			templateSchemaFile: "../testdata/bundle/simple-absolute-root.schema.json",
		},
		{
			// https://github.com/losisin/helm-values-schema-json/issues/176
			name: "bundle/multiple-values-with-id",
			config: &Config{
				Draft:           2020,
				Indent:          2,
				Bundle:          true,
				BundleRoot:      "..",
				BundleWithoutID: false,
				SchemaRoot: SchemaRoot{
					// Should be relative to CWD, which is this ./pkg dir
					Ref: "../testdata/bundle/simple-subschema.schema.json",
				},
				Nullable: NullableAuto,
				Values: []string{
					"../testdata/bundle/multiple-values-1.yaml",
					"../testdata/bundle/multiple-values-2.yaml",
				},
				Output: "../testdata/bundle/multiple-values_output.json",
			},
			templateSchemaFile: "../testdata/bundle/multiple-values.schema.json",
		},
		{
			// https://github.com/losisin/helm-values-schema-json/issues/176
			name: "bundle/multiple-values-without-id",
			config: &Config{
				Draft:           2020,
				Indent:          2,
				Bundle:          true,
				BundleRoot:      "..",
				BundleWithoutID: true,
				SchemaRoot: SchemaRoot{
					// Should be relative to CWD, which is this ./pkg dir
					Ref: "../testdata/bundle/simple-subschema.schema.json",
				},
				Nullable: NullableAuto,
				Values: []string{
					"../testdata/bundle/multiple-values-1.yaml",
					"../testdata/bundle/multiple-values-2.yaml",
				},
				Output: "../testdata/bundle/multiple-values-without-id_output.json",
			},
			templateSchemaFile: "../testdata/bundle/multiple-values-without-id.schema.json",
		},

		{
			// https://github.com/losisin/helm-values-schema-json/issues/210
			name: "bundle/ref-relative-to-id",
			config: &Config{
				Draft:      2020,
				Indent:     2,
				Bundle:     true,
				BundleRoot: "..",
				Nullable:   NullableAuto,
				Values: []string{
					"../testdata/bundle/ref-relative-to-id.yaml",
				},
				Output: "../testdata/bundle/ref-relative-to-id_output.json",
			},
			templateSchemaFile: "../testdata/bundle/ref-relative-to-id.schema.json",
		},
		{
			// https://github.com/losisin/helm-values-schema-json/issues/210
			name: "bundle/ref-relative-to-id-without-id",
			config: &Config{
				Draft:           2020,
				Indent:          2,
				Bundle:          true,
				BundleRoot:      "..",
				BundleWithoutID: true, // <!>
				Nullable:        NullableAuto,
				Values: []string{
					"../testdata/bundle/ref-relative-to-id.yaml",
				},
				Output: "../testdata/bundle/ref-relative-to-id-without-id_output.json",
			},
			templateSchemaFile: "../testdata/bundle/ref-relative-to-id-without-id.schema.json",
		},

		{
			name: "helm-docs",
			config: &Config{
				Draft:       2020,
				Indent:      2,
				UseHelmDocs: true,
				Nullable:    NullableAuto,
				Values: []string{
					"../testdata/helm-docs/values.yaml",
				},
				Output: "../testdata/helm-docs/values_output.json",
			},
			templateSchemaFile: "../testdata/helm-docs/values.schema.json",
		},
		{
			name: "shared annotations",
			config: &Config{
				Draft:    2020,
				Indent:   2,
				Nullable: NullableAuto,
				Values: []string{
					"../testdata/sharedAnnotations-1.yaml",
					"../testdata/sharedAnnotations-2.yaml",
				},
				Output: "../testdata/sharedAnnotations_output.json",
			},
			templateSchemaFile: "../testdata/sharedAnnotations.schema.json",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Cleanup(func() {
				if err := os.Remove(tt.config.Output); err != nil && !os.IsNotExist(err) {
					t.Errorf("failed to remove values.schema.json: %v", err)
				}
			})

			cwd, err := os.Getwd()
			require.NoError(t, err)
			tt.config.SchemaRoot.RefReferrer = ReferrerDir(cwd)

			ctx := contextWithTestLogger(t)
			err = GenerateJsonSchema(ctx, tt.config)
			require.NoError(t, err, "Error from pkg.GenerateJsonSchema")

			generatedBytes, err := os.ReadFile(tt.config.Output)
			require.NoError(t, err, "Error from os.ReadFile on config.Output")

			templateBytes, err := os.ReadFile(tt.templateSchemaFile)
			require.NoError(t, err, "Error from os.ReadFile on templateSchemaFile")

			// t.Logf("Generated output:\n%s\n", generatedBytes)

			var generatedSchema, templateSchema Schema
			require.NoError(t, json.Unmarshal(generatedBytes, &generatedSchema))
			require.NoError(t, json.Unmarshal(templateBytes, &templateSchema))
			testutil.Equalf(t, templateSchema, generatedSchema, "Generated JSON schema %q does not match the template", tt.templateSchemaFile)
		})
	}
}

func TestGenerateJsonSchema_Errors(t *testing.T) {
	cwd, err := os.Getwd()
	require.NoError(t, err)

	tests := []struct {
		name        string
		config      *Config
		setupFunc   func() error
		cleanupFunc func() error
		expectedErr error
	}{
		{
			name: "Missing values flag",
			config: &Config{
				Values: nil,
				Draft:  2020,
				Indent: 0,
			},
			expectedErr: errors.New("values flag is required"),
		},
		{
			name: "Too many stdin values",
			config: &Config{
				Values: []string{"-", "some-file.txt", "-"},
				Draft:  2020,
				Indent: 0,
			},
			expectedErr: errors.New("values flag must not contain multiple stdin (\"-f -\")"),
		},
		{
			name: "Invalid draft version",
			config: &Config{
				Values: []string{"../testdata/basic.yaml"},
				Draft:  5,
				Indent: 2,
			},
			expectedErr: errors.New("invalid draft version"),
		},
		{
			name: "Negative indentation number",
			config: &Config{
				Values: []string{"../testdata/basic.yaml"},
				Draft:  2020,
				Output: "testdata/failure/output_readonly_schema.json",
				Indent: 0,
			},
			expectedErr: errors.New("indentation must be a positive number"),
		},
		{
			name: "Odd indentation number",
			config: &Config{
				Values: []string{"../testdata/basic.yaml"},
				Draft:  2020,
				Output: "testdata/failure/output_readonly_schema.json",
				Indent: 1,
			},
			expectedErr: errors.New("indentation must be an even number"),
		},
		{
			name: "Missing file",
			config: &Config{
				Values: []string{"missing.yaml"},
				Draft:  2020,
				Indent: 4,
			},
			expectedErr: errors.New("error reading YAML file(s)"),
		},
		{
			name: "Fail Unmarshal",
			config: &Config{
				Values: []string{"../testdata/fail"},
				Output: "testdata/failure/output_readonly_schema.json",
				Draft:  2020,
				Indent: 4,
			},
			expectedErr: errors.New("error unmarshalling YAML"),
		},
		{
			name: "Read-only filesystem",
			config: &Config{
				Values: []string{"../testdata/basic.yaml"},
				Output: "testdata/failure/output_readonly_schema.json",
				Draft:  2020,
				Indent: 4,
			},
			expectedErr: errors.New("write output schema:"),
		},
		{
			name: "bundle invalid cache min duration",
			config: &Config{
				Draft:          2020,
				Indent:         4,
				Bundle:         true,
				BundleRoot:     "..",
				BundleCacheMin: "not-a-duration",
				Values: []string{
					"../testdata/bundle/simple.yaml",
				},
				Output: "../testdata/bundle_output.json",
			},
			expectedErr: errors.New("parse bundle cache min duration"),
		},
		{
			name: "bundle invalid root path",
			config: &Config{
				Draft:      2020,
				Indent:     4,
				Bundle:     true,
				BundleRoot: "\000", // null byte is invalid in both linux & windows
				Values: []string{
					"../testdata/bundle/simple.yaml",
				},
				Output: "../testdata/bundle_output.json",
			},
			expectedErr: errors.New(testutil.PerGOOS{
				Default: "bundle root \x00: open " + cwd + "/\x00: invalid argument",
				Windows: "bundle root \x00: get absolute path: invalid argument",
			}.String()),
		},
		{
			name: "bundle wrong root path",
			config: &Config{
				Draft:      2020,
				Indent:     4,
				Bundle:     true,
				BundleRoot: ".",
				Values: []string{
					"../testdata/bundle/simple.yaml",
				},
				Output: "../testdata/bundle_output.json",
			},
			expectedErr: errors.New("path escapes from parent"),
		},
		{
			name: "bundle invalid root ref file",
			config: &Config{
				Draft:      2020,
				Indent:     4,
				Bundle:     true,
				BundleRoot: "..",
				SchemaRoot: SchemaRoot{
					Ref: "::",
				},
				Values: []string{
					"../testdata/bundle/simple.yaml",
				},
				Output: "../testdata/bundle_output.json",
			},
			expectedErr: errors.New("bundle schemas: /$ref: parse \"::\": missing protocol scheme"),
		},
		{
			name: "invalid k8s ref alias",
			config: &Config{
				Draft:            2020,
				Indent:           4,
				K8sSchemaURL:     "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/refs/heads/master/{{ .K8sSchemaVersion }}/",
				K8sSchemaVersion: "",
				Values: []string{
					"../testdata/k8sRef.yaml",
				},
				Output: "../testdata/k8sRef_output.json",
			},
			expectedErr: errors.New("/properties/memory: must set k8sSchemaVersion config when using \"$ref: $k8s/...\""),
		},
		{
			// When a local schema file (loaded during bundling) contains $ref: $k8s/...,
			// the error should be about the missing k8sSchemaVersion, not "no such file or directory".
			name: "k8s ref alias in external schema loaded during bundling",
			config: &Config{
				Draft:            2020,
				Indent:           4,
				Bundle:           true,
				BundleRoot:       "../testdata/bundle",
				K8sSchemaURL:     "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/refs/heads/master/{{ .K8sSchemaVersion }}/",
				K8sSchemaVersion: "",
				Values: []string{
					"../testdata/bundle/k8s-alias.yaml",
				},
				Output: "../testdata/bundle/k8s-alias_output.json",
			},
			expectedErr: errors.New("must set k8sSchemaVersion config when using \"$ref: $k8s/...\""),
		},
		{
			name: "invalid subschema type",
			config: &Config{
				Draft:  2020,
				Indent: 4,
				Values: []string{
					"../testdata/fail-type.yaml",
				},
				Output: "../testdata/fail-type_output.json",
			},
			expectedErr: errors.New("/nameOverride: parse @schema comments: type: invalid type, must be one of: array, boolean, integer, null, number, object, string"),
		},
		{
			name: "invalid helm-docs comment",
			config: &Config{
				Draft:       2020,
				Indent:      4,
				UseHelmDocs: true,
				Values: []string{
					"../testdata/helm-docs/values-fail.yaml",
				},
				Output: "../testdata/helm-docs/values-fail_output.json",
			},
			expectedErr: errors.New("parse schema: /foo: parse helm-docs comment: '# @schema' comments are not supported in helm-docs comments."),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Cleanup(func() {
				if err := os.Remove(tt.config.Output); err != nil && !os.IsNotExist(err) {
					t.Errorf("failed to remove values.schema.json: %v", err)
				}
			})
			if tt.cleanupFunc != nil {
				t.Cleanup(func() {
					err := tt.cleanupFunc()
					assert.NoError(t, err)
				})
			}

			if tt.setupFunc != nil {
				err := tt.setupFunc()
				assert.NoError(t, err)
			}

			ctx := contextWithTestLogger(t)
			err = GenerateJsonSchema(ctx, tt.config)
			assert.Error(t, err)
			if err != nil {
				assert.Contains(t, err.Error(), tt.expectedErr.Error())
			}
		})
	}
}

func TestGenerateJsonSchema_AbsInputError(t *testing.T) {
	testutil.MakeGetwdFail(t)

	ctx := contextWithTestLogger(t)
	err := GenerateJsonSchema(ctx, &Config{
		Values: []string{"foo/bar.yaml"},
		Draft:  2020,
		Indent: 4,
	})
	require.ErrorContains(t, err, "read --values=\"foo/bar.yaml\": get absolute path:")
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestGenerateJsonSchema_AbsOutputError(t *testing.T) {
	input := testutil.WriteTempFile(t, "values-*.yaml", []byte(""))
	testutil.MakeGetwdFail(t)

	ctx := contextWithTestLogger(t)
	err := GenerateJsonSchema(ctx, &Config{
		Values: []string{input.Name()}, // unaffected by failing [os.Getwd] because it is an absolute path
		Output: "foo.json",
		Draft:  2020,
		Indent: 4,
		Bundle: true,
	})
	require.ErrorContains(t, err, "output foo.json: get absolute path: ")
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestGenerateJsonSchema_AbsBundleRootError(t *testing.T) {
	input := testutil.WriteTempFile(t, "values-*.yaml", []byte(""))
	testutil.MakeGetwdFail(t)

	ctx := contextWithTestLogger(t)
	err := GenerateJsonSchema(ctx, &Config{
		Values:     []string{input.Name()}, // unaffected by failing [os.Getwd] because it is an absolute path
		Output:     "/tmp/foo.json",        // unaffected by failing [os.Getwd] because it is an absolute path
		Draft:      2020,
		Indent:     4,
		Bundle:     true,
		BundleRoot: "foo",
	})
	require.ErrorContains(t, err, "bundle root foo: get absolute path: ")
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestGenerateJsonSchema_LogsRefs(t *testing.T) {
	dir := testutil.CreateTempDir(t, "schema-refs-*")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "sub.schema.json"), []byte(`{"type":"object"}`), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "values.yaml"), []byte(""+
		"foo: {} # @schema $ref: ./sub.schema.json\n"+
		"bar: {} # @schema $ref: ./sub.schema.json\n"), 0o644))
	t.Chdir(dir)

	ctx, logs := contextWithLogBuffer(t)
	require.NoError(t, GenerateJsonSchema(ctx, &Config{
		Values:     []string{"values.yaml"},
		Output:     "values.schema.json",
		Draft:      2020,
		Indent:     2,
		Bundle:     true,
		BundleRoot: ".",
	}))

	// Loaded once, even though referenced twice
	assert.Contains(t, logs.String(), "  new  1 ref\n")
}

func TestGenerateForCharts(t *testing.T) {
	dir := testutil.CreateTempDir(t, "schema-charts-*")
	chartA := filepath.Join(dir, "chart-a")
	chartB := filepath.Join(dir, "chart-b")
	require.NoError(t, os.MkdirAll(chartA, 0o755))
	require.NoError(t, os.MkdirAll(chartB, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(chartA, "values.yaml"), []byte("foo: bar\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(chartA, ".schema.yaml"), []byte("output: custom.schema.json\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(chartB, "values.yaml"), []byte("lorem: 123\n"), 0o644))

	cwdBefore, err := os.Getwd()
	require.NoError(t, err)

	cmd := NewCmd()
	cb, err := NewConfigBuilder(cmd)
	require.NoError(t, err)

	ctx, logs := contextWithLogBuffer(t)
	require.NoError(t, GenerateForCharts(ctx, []string{chartA, chartB}, cb, true, NewDefaultHTTPCache()))

	cwdAfter, err := os.Getwd()
	require.NoError(t, err)
	testutil.Equal(t, cwdBefore, cwdAfter, "working directory")

	assert.FileExists(t, filepath.Join(chartA, "custom.schema.json"))
	assert.NoFileExists(t, filepath.Join(chartA, "values.schema.json"))
	assert.FileExists(t, filepath.Join(chartB, "values.schema.json"))

	testutil.Equal(t, ""+
		" ✓ "+chartA+"  custom.schema.json  183B  new\n"+
		" ✓ "+chartB+"  values.schema.json  186B  new\n"+
		"\n"+
		" ✓ 2 of 2 schemas generated\n", logs.String())
}

func TestGenerateForCharts_SharedHTTPCache(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		requests++
		w.Header().Set("Cache-Control", "max-age=100")
		_, _ = w.Write([]byte(`{"type": "string"}`))
	}))
	t.Cleanup(server.Close)

	dir := testutil.CreateTempDir(t, "schema-charts-*")
	values := "foo: bar # @schema $ref: " + server.URL + "/schema.json\n"
	var charts []string
	for _, name := range []string{"chart-a", "chart-b"} {
		chart := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(chart, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(chart, "values.yaml"), []byte(values), 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(chart, ".schema.yaml"), []byte("bundle: true\n"), 0o644))
		charts = append(charts, chart)
	}

	cb, err := NewConfigBuilder(NewCmd())
	require.NoError(t, err)

	cache := NewHTTPMemoryCache(NopHTTPCache(time.Now()))
	ctx, _ := contextWithLogBuffer(t)
	require.NoError(t, GenerateForCharts(ctx, charts, cb, true, cache))

	assert.Equal(t, 1, requests, "second chart must reuse the cached response")
	assert.Contains(t, cache.m, server.URL+"/schema.json")
}

func TestGenerateForCharts_PartialFailure(t *testing.T) {
	dir := testutil.CreateTempDir(t, "schema-charts-*")
	noValues := filepath.Join(dir, "no-values")
	chartB := filepath.Join(dir, "chart-b")
	require.NoError(t, os.MkdirAll(noValues, 0o755))
	require.NoError(t, os.MkdirAll(chartB, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(chartB, "values.yaml"), []byte("lorem: 123\n"), 0o644))

	cb, err := NewConfigBuilder(NewCmd())
	require.NoError(t, err)

	ctx, logs := contextWithLogBuffer(t)
	err = GenerateForCharts(ctx, []string{noValues, chartB}, cb, true, NewDefaultHTTPCache())
	require.ErrorIs(t, err, ErrExit)

	assert.FileExists(t, filepath.Join(chartB, "values.schema.json"), "must continue after a failed chart")
	assert.Contains(t, logs.String(), " ✗ "+noValues+"  read --values=")
	assert.Contains(t, logs.String(), " ✓ "+chartB+"  values.schema.json")
	assert.Contains(t, logs.String(), "\n ✗ 1 of 2 schemas generated\n")
}

func TestGenerateForCharts_CurrentDir(t *testing.T) {
	dir := testutil.CreateTempDir(t, "schema-chart-*")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "values.yaml"), []byte("lorem: 123\n"), 0o644))
	t.Chdir(dir)

	cb, err := NewConfigBuilder(NewCmd())
	require.NoError(t, err)

	ctx, logs := contextWithLogBuffer(t)
	require.NoError(t, GenerateForCharts(ctx, []string{"."}, cb, false, NewDefaultHTTPCache()))

	// Neither a chart name prefix, nor a summary
	testutil.Equal(t, " ✓ values.schema.json  186B  new\n", logs.String())
}

func hideKeysAndDropTook(attr slog.Attr) slog.Attr {
	if attr.Key == "took" {
		return slog.Attr{}
	}
	return hideKeys(attr)
}

func hideKeys(attr slog.Attr) slog.Attr {
	attr.Key = ""
	return attr
}

func TestAssertStdioUsage(t *testing.T) {
	tests := []struct {
		name    string
		config  Config
		wantErr string
	}{
		{
			name:   "files",
			config: Config{Values: []string{"values.yaml"}, Output: "values.schema.json"},
		},
		{
			name:    "stdin",
			config:  Config{Values: []string{"values.yaml", "-"}, Output: "values.schema.json"},
			wantErr: `reading values from stdin (--values="-") is not supported`,
		},
		{
			name:    "stdout",
			config:  Config{Values: []string{"values.yaml"}, Output: "-"},
			wantErr: `writing the schema to stdout (--output="-") is not supported`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := assertStdioUsage(&tt.config, true)
			if tt.wantErr == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tt.wantErr)
			}
		})
	}
}

func TestChartError(t *testing.T) {
	err := errors.New("dummy error")

	t.Run("single chart current directory", func(t *testing.T) {
		assert.Same(t, err, chartError("load config", ".", false, err), "current dir has no prefix")
	})

	t.Run("single chart other directory", func(t *testing.T) {
		wrapped := chartError("load config", "./foo", false, err)
		require.EqualError(t, wrapped, `load config for chart "./foo": dummy error`)
		require.ErrorIs(t, wrapped, err)
	})

	t.Run("multiple charts", func(t *testing.T) {
		wrapped := chartError("load config", ".", true, err)
		require.EqualError(t, wrapped, `load config for chart ".": dummy error`)
		require.ErrorIs(t, wrapped, err)
	})
}

func TestGenerateForCharts_Errors(t *testing.T) {
	dir := testutil.CreateTempDir(t, "schema-charts-*")
	invalidConfig := filepath.Join(dir, "invalid-config")
	noValues := filepath.Join(dir, "no-values")
	require.NoError(t, os.MkdirAll(invalidConfig, 0o755))
	require.NoError(t, os.MkdirAll(noValues, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(invalidConfig, ".schema.yaml"), []byte(`draft: "invalid"`), 0o644))

	tests := []struct {
		name    string
		dir     string
		wantErr string // returned as error
		wantLog string // logged as error, and only ErrExit is returned
	}{
		{
			name:    "invalid config",
			dir:     invalidConfig,
			wantErr: fmt.Sprintf("load config for chart %q: ", invalidConfig),
		},
		{
			name:    "chart dir not found",
			dir:     filepath.Join(dir, "does-not-exist"),
			wantLog: fmt.Sprintf(" ✗ %s  read --values=%q: ", filepath.Join(dir, "does-not-exist"), filepath.Join(dir, "does-not-exist", "values.yaml")),
		},
		{
			name:    "generate error",
			dir:     noValues,
			wantLog: fmt.Sprintf(" ✗ %s  ", noValues),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cwdBefore, err := os.Getwd()
			require.NoError(t, err)

			cb, err := NewConfigBuilder(NewCmd())
			require.NoError(t, err)

			ctx, logs := contextWithLogBuffer(t)
			err = GenerateForCharts(ctx, []string{tt.dir}, cb, false, NewDefaultHTTPCache())
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
			} else {
				require.ErrorIs(t, err, ErrExit)
			}
			assert.Contains(t, logs.String(), tt.wantLog)
			assert.NotContains(t, logs.String(), "schemas generated", "no summary when single chart")

			cwdAfter, err := os.Getwd()
			require.NoError(t, err)
			testutil.Equal(t, cwdBefore, cwdAfter, "working directory must be restored")
		})
	}
}

func TestResolvePath(t *testing.T) {
	absPath := filepath.Join(testutil.CreateTempDir(t, "schema-abs-*"), "values.yaml")

	tests := []struct {
		name string
		dir  string
		path string
		want string
	}{
		{name: "relative", dir: "chart", path: "values.yaml", want: filepath.Join("chart", "values.yaml")},
		{name: "relative with forward slashes", dir: "chart", path: "sub/values.yaml", want: filepath.Join("chart", "sub", "values.yaml")},
		{name: "parent dir", dir: filepath.Join("charts", "a"), path: "../values.yaml", want: filepath.Join("charts", "values.yaml")},
		{name: "current dir", dir: ".", path: "./values.yaml", want: "values.yaml"},
		{name: "dot path is the dir", dir: "chart", path: ".", want: "chart"},
		{name: "absolute", dir: "chart", path: absPath, want: absPath},
		{name: "rooted", dir: "chart", path: "/foo/bar", want: "/foo/bar"},
		{name: "stdin/stdout", dir: "chart", path: "-", want: "-"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.Equal(t, tt.want, resolvePath(tt.dir, tt.path))
		})
	}
}

func TestIsWorkingDirRelative(t *testing.T) {
	isWindows := runtime.GOOS == "windows"

	tests := []struct {
		path string
		want bool
	}{
		{path: "values.yaml", want: true},
		{path: "sub/values.yaml", want: true},
		{path: "../values.yaml", want: true},
		{path: ".", want: true},
		{path: "", want: true},
		{path: "/foo/bar", want: false},
		// Backslashes are only path separators on Windows
		{path: `\foo\bar`, want: !isWindows},
		{path: `C:\foo\bar`, want: !isWindows},
		{path: `C:foo`, want: !isWindows},
		{path: `\\server\share\foo`, want: !isWindows},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			testutil.Equal(t, tt.want, isWorkingDirRelative(tt.path))
		})
	}
}

func TestConfig_rebasePaths(t *testing.T) {
	absValues := filepath.Join(testutil.CreateTempDir(t, "schema-abs-*"), "values.yaml")

	tests := []struct {
		name   string
		dir    string
		config Config
		want   Config
	}{
		{
			name: "relative paths",
			dir:  filepath.FromSlash("charts/a"),
			config: Config{
				Values:     []string{"values.yaml", "../shared/values.yaml"},
				Output:     "values.schema.json",
				BundleRoot: "..",
			},
			want: Config{
				Values:     []string{filepath.FromSlash("charts/a/values.yaml"), filepath.FromSlash("charts/shared/values.yaml")},
				Output:     filepath.FromSlash("charts/a/values.schema.json"),
				BundleRoot: "charts",
				BaseDir:    filepath.FromSlash("charts/a"),
			},
		},
		{
			name: "empty bundle root is the chart dir",
			dir:  "chart",
			want: Config{
				Values:     []string{},
				Output:     "chart",
				BundleRoot: "chart",
				BaseDir:    "chart",
			},
		},
		{
			name: "stdin, stdout, and absolute paths are kept",
			dir:  "chart",
			config: Config{
				Values:     []string{"-", absValues},
				Output:     "-",
				BundleRoot: filepath.Dir(absValues),
			},
			want: Config{
				Values:     []string{"-", absValues},
				Output:     "-",
				BundleRoot: filepath.Dir(absValues),
				BaseDir:    "chart",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := tt.config
			config.rebasePaths(tt.dir)
			testutil.Equal(t, tt.want, config)
		})
	}
}

func TestConfig_rebasePaths_DoesNotModifyOriginalValues(t *testing.T) {
	values := []string{"values.yaml"}
	config := Config{Values: values}
	config.rebasePaths("chart")
	testutil.Equal(t, []string{"values.yaml"}, values)
}

func TestGenerateJsonSchema_AdditionalProperties(t *testing.T) {
	tests := []struct {
		name                   string
		noAdditionalProperties bool
		additionalProperties   *bool
		expected               any
	}{
		{
			name:                 "AdditionalProperties set to true",
			additionalProperties: new(true),
			expected:             true,
		},
		{
			name:                 "AdditionalProperties set to false",
			additionalProperties: new(false),
			expected:             false,
		},
		{
			name:                 "AdditionalProperties not set",
			additionalProperties: nil,
			expected:             nil,
		},
		{
			name:                   "AdditionalProperties not set, but NoAdditionalProperties set",
			additionalProperties:   nil,
			noAdditionalProperties: true,
			expected:               false,
		},
		{
			name:                   "NoAdditionalProperties set, but AdditionalProperties set to true",
			additionalProperties:   new(true),
			noAdditionalProperties: true,
			expected:               true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := &Config{
				Values:                 []string{"../testdata/empty.yaml"},
				Output:                 "../testdata/empty.schema.json",
				Draft:                  2020,
				Indent:                 4,
				NoAdditionalProperties: tt.noAdditionalProperties,
				SchemaRoot: SchemaRoot{
					ID:                   "",
					Title:                "",
					Description:          "",
					AdditionalProperties: tt.additionalProperties,
				},
			}

			ctx := contextWithTestLogger(t)
			err := GenerateJsonSchema(ctx, config)
			assert.NoError(t, err)

			generatedBytes, err := os.ReadFile(config.Output)
			assert.NoError(t, err)

			var generatedSchema map[string]any
			err = json.Unmarshal(generatedBytes, &generatedSchema)
			assert.NoError(t, err)

			if tt.expected == nil {
				_, exists := generatedSchema["additionalProperties"]
				assert.False(t, exists, "additionalProperties should not be present in the generated schema")
			} else {
				testutil.Equal(t, tt.expected, generatedSchema["additionalProperties"], "additionalProperties value mismatch")
			}

			if err := os.Remove(config.Output); err != nil && !os.IsNotExist(err) {
				t.Errorf("failed to remove values.schema.json: %v", err)
			}
		})
	}
}

func TestApplyPostProcessing_ErrorRecursive(t *testing.T) {
	schema := &Schema{}
	schema.Not = schema

	_, err := applyPostProcessing(t.Context(), &DefaultConfig, schema, NewDefaultHTTPCache())
	require.EqualError(t, err, "/not: circular reference detected in schema")
}

func TestReadInputFile_ReadFile(t *testing.T) {
	cwd, err := os.Getwd()
	require.NoError(t, err)

	var stdin io.Reader = nil // should not be used
	referrer, content, err := readInputFile(stdin, "generator_test.go", "")
	require.NoError(t, err)

	testutil.Equal(t, cwd, referrer.dir, "Referrer")
	assert.NotEmpty(t, content)
}

func TestReadInputFile_FileNotFound(t *testing.T) {
	var stdin io.Reader = nil // should not be used
	_, _, err := readInputFile(stdin, "file_that_does_not_exist.txt", "")
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestReadInputFile_Stdin(t *testing.T) {
	stdin := strings.NewReader("hello this is text from stdin\n")

	cwd, err := os.Getwd()
	require.NoError(t, err)

	referrer, content, err := readInputFile(stdin, "-", "")
	require.NoError(t, err)

	testutil.Equal(t, "hello this is text from stdin\n", string(content), "Stdin content should equal")
	testutil.Equal(t, cwd, referrer.dir, "Referrer")
}

func TestReadInputFile_StdinBaseDir(t *testing.T) {
	stdin := strings.NewReader("hello\n")

	cwd, err := os.Getwd()
	require.NoError(t, err)

	referrer, _, err := readInputFile(stdin, "-", "some-chart")
	require.NoError(t, err)
	testutil.Equal(t, filepath.Join(cwd, "some-chart"), referrer.dir, "Referrer")
}

type ReaderWriterWithError struct {
	Err error
}

func (r ReaderWriterWithError) Read([]byte) (int, error) {
	return 0, r.Err
}

func (r ReaderWriterWithError) Write([]byte) (int, error) {
	return 0, r.Err
}

func TestReadInputFile_StdinError(t *testing.T) {
	stdin := ReaderWriterWithError{errors.New("testing error")}
	_, _, err := readInputFile(stdin, "-", "")
	require.ErrorContains(t, err, "error reading from stdin: testing error")
}

func TestReadInputFile_StdinCwdError(t *testing.T) {
	testutil.MakeGetwdFail(t)

	stdin := strings.NewReader("hello\n")
	_, _, err := readInputFile(stdin, "-", "")
	require.ErrorContains(t, err, "get directory as referrer for stdin:")
}

func TestWriteOutput_JSONError(t *testing.T) {
	schema := &Schema{Const: func() {}}

	_, _, err := WriteOutput(schema, os.DevNull, "  ")
	require.ErrorContains(t, err, "marshal from Go func() within \"/const\"")
}

func TestWriteOutputFile_WriteToFile(t *testing.T) {
	var stdout io.Writer = nil
	before, after, err := writeOutputFile(stdout, "some_example_output.txt", []byte("some content\n"))
	require.NoError(t, err)
	assert.Equal(t, 0, before, "before")
	assert.Equal(t, 13, after, "after")
	require.FileExists(t, "some_example_output.txt")
	content, err := os.ReadFile("some_example_output.txt")
	require.NoError(t, err)
	testutil.Equal(t, "some content\n", string(content))

	defer func() {
		_ = os.Remove("some_example_output.txt")
	}()
}

func TestWriteOutputFile_UnchangedContentIsNotRewritten(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "values.schema.json")
	content := []byte("some content\n")
	_, _, err := writeOutputFile(nil, path, content)
	require.NoError(t, err)

	before, err := os.Stat(path)
	require.NoError(t, err)

	// Make sure a rewrite would be observable on filesystems with coarse
	// modification time resolution.
	stale := before.ModTime().Add(-time.Hour)
	require.NoError(t, os.Chtimes(path, stale, stale))

	sizeBefore, sizeAfter, err := writeOutputFile(nil, path, content)
	require.NoError(t, err)
	assert.Equal(t, 13, sizeBefore, "size before unchanged write")
	assert.Equal(t, 13, sizeAfter, "size after unchanged write")

	after, err := os.Stat(path)
	require.NoError(t, err)
	testutil.Equal(t, stale.UnixNano(), after.ModTime().UnixNano())

	// A changed schema must still be written.
	sizeBefore, sizeAfter, err = writeOutputFile(nil, path, []byte("other content\n"))
	require.NoError(t, err)
	assert.Equal(t, 13, sizeBefore, "size before changed write")
	assert.Equal(t, 14, sizeAfter, "size after changed write")
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	testutil.Equal(t, "other content\n", string(got))
}

func TestWriteOutputFile_WriteToStdout(t *testing.T) {
	var stdout bytes.Buffer
	before, after, err := writeOutputFile(&stdout, "-", []byte("some stdout content\n"))
	require.NoError(t, err)
	assert.Equal(t, 0, before, "before")
	assert.Equal(t, 20, after, "after")
	testutil.Equal(t, "some stdout content\n", stdout.String())
	assert.NoFileExists(t, "-")

	defer func() {
		// Just in case it creates a file
		_ = os.Remove("-")
	}()
}

func TestStyledOutput(t *testing.T) {
	path := filepath.Join("charts", "foo", "values.schema.json")
	assert.Equal(t, clilog.Unstyled("<stdout>"), styledOutput("-"))
	assert.Equal(t, clilog.Unstyled("values.schema.json").FileLink(path), styledOutput(path))
}

func TestStyledSizeDiff(t *testing.T) {
	tests := []struct {
		name   string
		before int
		after  int
		want   any
	}{
		{name: "new", before: 0, after: 100, want: clilog.Styled("new", clilog.DiffAdd)},
		{name: "unchanged", before: 100, after: 100, want: clilog.Styled("unchanged", clilog.Muted)},
		{name: "grew", before: 100, after: 5000, want: clilog.Styled("+4KB", clilog.DiffAdd)},
		{name: "shrunk", before: 5000, after: 100, want: clilog.Styled("-4KB", clilog.DiffRemove)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, styledSizeDiff(tt.before, tt.after))
		})
	}
}

func TestGenerateJsonSchema_K8sAliasInExternalSchema(t *testing.T) {
	// When a local schema file referenced from values.yaml contains $ref: $k8s/...,
	// bundling should expand the alias and load the referenced schema — not fail
	// with "no such file or directory $k8s/...".
	//
	// K8sSchemaURL "." is used so the expanded ref points to the local _definitions.json
	// stub, avoiding network calls in the test.
	t.Parallel()

	outputFile := "../testdata/bundle/k8s-alias-success_output.json"
	t.Cleanup(func() { _ = os.Remove(outputFile) })

	config := &Config{
		Draft:            2020,
		Indent:           4,
		Bundle:           true,
		BundleWithoutID:  true,
		BundleRoot:       "../testdata/bundle",
		K8sSchemaURL:     ".",
		K8sSchemaVersion: "test",
		Values:           []string{"../testdata/bundle/k8s-alias.yaml"},
		Output:           outputFile,
	}

	ctx := contextWithTestLogger(t)
	require.NoError(t, GenerateJsonSchema(ctx, config))

	out, err := os.ReadFile(outputFile)
	require.NoError(t, err)
	assert.NotContains(t, string(out), "$k8s/", "all $k8s/ aliases should be expanded")
	assert.Contains(t, string(out), "initialDelaySeconds", "stub probe schema should be bundled in output")
}

func TestWriteOutputFile_WriteToStdoutError(t *testing.T) {
	stdout := ReaderWriterWithError{errors.New("testing error")}
	_, _, err := writeOutputFile(&stdout, "-", []byte("some stdout content\n"))
	require.ErrorContains(t, err, "write schema to stdout: testing error")

	defer func() {
		// Just in case it creates a file
		_ = os.Remove("-")
	}()
}

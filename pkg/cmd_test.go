package pkg

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/losisin/helm-values-schema-json/v3/internal/clilog"
	"github.com/losisin/helm-values-schema-json/v3/internal/omap"
	"github.com/losisin/helm-values-schema-json/v3/internal/testutil"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExecute(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		wantErr   string
		wantErrIs error
		wantOut   string
		wantLog   string
	}{
		{
			name:    "success",
			args:    []string{"--values=../testdata/basic.yaml", "--output=" + os.DevNull},
			wantLog: " ✓ " + filepath.Base(os.DevNull) + "  ",
		},
		{
			name:      "fail reading config",
			args:      []string{"--config=nonexisting.yaml"},
			wantErrIs: os.ErrNotExist,
		},
		{
			name:      "fail execution",
			args:      []string{"--values=/non/existing/file.yaml"},
			wantErrIs: ErrExit,
			wantLog:   "error reading YAML file(s)",
		},
		{
			name:    "fail finding charts",
			args:    []string{"--recursive", "non-existing-dir"},
			wantErr: `directory "non-existing-dir": `,
		},
		{
			name:    "values file as arg",
			args:    []string{"../testdata/basic.yaml"},
			wantErr: `"../testdata/basic.yaml" is not a directory (did you mean "--values ../testdata/basic.yaml"?)`,
		},
		{
			name:    "fail stdin with recursive",
			args:    []string{"--recursive", "--values=-", "../testdata/helm-docs"},
			wantErr: `reading values from stdin (--values="-") is not supported when targeting multiple charts or using --recursive`,
		},
		{
			name:    "version flag",
			args:    []string{"--version"},
			wantOut: "helm schema version test\n",
		},
		{
			name:    "version subcommand",
			args:    []string{"version"},
			wantOut: "helm schema version test\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := NewCmd()
			cmd.Version = "test"
			var buf bytes.Buffer
			cmd.SetOut(&buf)
			cmd.SetErr(&buf)
			cmd.SetArgs(append(tt.args, "--color=never"))
			ctx, logs := contextWithLogBuffer(t)
			err := cmd.ExecuteContext(ctx)
			switch {
			case tt.wantErrIs != nil:
				assert.ErrorIs(t, err, tt.wantErrIs)
			case tt.wantErr != "":
				assert.ErrorContains(t, err, tt.wantErr)
			default:
				assert.NoError(t, err)
			}
			testutil.Equal(t, tt.wantOut, buf.String())
			assert.Contains(t, logs.String(), tt.wantLog)
		})
	}
}

func TestParseFlagsPass(t *testing.T) {
	cwd, err := os.Getwd()
	require.NoError(t, err)

	tests := []struct {
		args []string
		conf Config
	}{
		{
			[]string{"--values", "values.yaml"},
			Config{
				Values:              []string{"values.yaml"},
				Output:              "values.schema.json",
				Draft:               2020,
				Indent:              2,
				K8sSchemaURL:        "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/master/{{ .K8sSchemaVersion }}/",
				BundleRoot:          ".",
				BaseDir:             ".",
				MarkdownDescription: MarkdownDescriptionKeep,
				Nullable:            NullableAuto,
				BundleStripSchema:   BundleStripSchemaAuto,
			},
		},
		{
			[]string{"-f", "values.yaml"},
			Config{
				Values:              []string{"values.yaml"},
				Output:              "values.schema.json",
				Draft:               2020,
				Indent:              2,
				K8sSchemaURL:        "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/master/{{ .K8sSchemaVersion }}/",
				BundleRoot:          ".",
				BaseDir:             ".",
				MarkdownDescription: MarkdownDescriptionKeep,
				Nullable:            NullableAuto,
				BundleStripSchema:   BundleStripSchemaAuto,
			},
		},

		{
			[]string{"--values", "values1.yaml values2.yaml", "--indent", "8"},
			Config{
				Values:              []string{"values1.yaml values2.yaml"},
				Output:              "values.schema.json",
				Draft:               2020,
				Indent:              8,
				K8sSchemaURL:        "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/master/{{ .K8sSchemaVersion }}/",
				BundleRoot:          ".",
				BaseDir:             ".",
				MarkdownDescription: MarkdownDescriptionKeep,
				Nullable:            NullableAuto,
				BundleStripSchema:   BundleStripSchemaAuto,
			},
		},

		{
			[]string{"--values", "values.yaml", "--output", "my.schema.json", "--draft", "2019", "--indent", "8"},
			Config{
				Values:              []string{"values.yaml"},
				Output:              "my.schema.json",
				Draft:               2019,
				Indent:              8,
				K8sSchemaURL:        "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/master/{{ .K8sSchemaVersion }}/",
				BundleRoot:          ".",
				BaseDir:             ".",
				MarkdownDescription: MarkdownDescriptionKeep,
				Nullable:            NullableAuto,
				BundleStripSchema:   BundleStripSchemaAuto,
			},
		},

		{
			[]string{"--values", "values.yaml", "--output", "my.schema.json", "--draft", "2019", "--k8s-schema-url", "foobar"},
			Config{
				Values:              []string{"values.yaml"},
				Output:              "my.schema.json",
				Draft:               2019,
				Indent:              2,
				K8sSchemaURL:        "foobar",
				BundleRoot:          ".",
				BaseDir:             ".",
				MarkdownDescription: MarkdownDescriptionKeep,
				Nullable:            NullableAuto,
				BundleStripSchema:   BundleStripSchemaAuto,
			},
		},

		{
			[]string{"--values", "values.yaml", "--schema-root.id", "http://example.com/schema", "--schema-root.ref", "schema/product.json", "--schema-root.title", "MySchema", "--schema-root.description", "My schema description"},
			Config{
				Values:              []string{"values.yaml"},
				Output:              "values.schema.json",
				Draft:               2020,
				Indent:              2,
				K8sSchemaURL:        "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/master/{{ .K8sSchemaVersion }}/",
				BundleRoot:          ".",
				BaseDir:             ".",
				MarkdownDescription: MarkdownDescriptionKeep,
				Nullable:            NullableAuto,
				BundleStripSchema:   BundleStripSchemaAuto,
				SchemaRoot: SchemaRoot{
					ID:          "http://example.com/schema",
					Ref:         "schema/product.json",
					RefReferrer: ReferrerDir(cwd),
					Title:       "MySchema",
					Description: "My schema description",
				},
			},
		},

		{
			[]string{"--bundle", "--bundle-root", "/foo/bar", "--bundle-without-id", "--bundle-strip-schema", "keep"},
			Config{
				Values:              []string{"values.yaml"},
				Indent:              2,
				Output:              "values.schema.json",
				Draft:               2020,
				K8sSchemaURL:        "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/master/{{ .K8sSchemaVersion }}/",
				BaseDir:             ".",
				Bundle:              true,
				BundleRoot:          "/foo/bar",
				BundleWithoutID:     true,
				MarkdownDescription: MarkdownDescriptionKeep,
				Nullable:            NullableAuto,
				BundleStripSchema:   BundleStripSchemaKeep,
			},
		},
		{
			[]string{"--bundle=true", "--bundle-root", "/foo/bar", "--bundle-without-id=true"},
			Config{
				Values:              []string{"values.yaml"},
				Indent:              2,
				Output:              "values.schema.json",
				Draft:               2020,
				K8sSchemaURL:        "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/master/{{ .K8sSchemaVersion }}/",
				BaseDir:             ".",
				Bundle:              true,
				BundleRoot:          "/foo/bar",
				BundleWithoutID:     true,
				MarkdownDescription: MarkdownDescriptionKeep,
				Nullable:            NullableAuto,
				BundleStripSchema:   BundleStripSchemaAuto,
			},
		},
		{
			[]string{"--bundle=false", "--bundle-root", "", "--bundle-without-id=false"},
			Config{
				Values:              []string{"values.yaml"},
				Indent:              2,
				Output:              "values.schema.json",
				Draft:               2020,
				K8sSchemaURL:        "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/master/{{ .K8sSchemaVersion }}/",
				BaseDir:             ".",
				Bundle:              false,
				BundleRoot:          ".",
				BundleWithoutID:     false,
				MarkdownDescription: MarkdownDescriptionKeep,
				Nullable:            NullableAuto,
				BundleStripSchema:   BundleStripSchemaAuto,
			},
		},

		{
			[]string{"--use-helm-docs"},
			Config{
				Values:              []string{"values.yaml"},
				Indent:              2,
				Output:              "values.schema.json",
				Draft:               2020,
				K8sSchemaURL:        "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/master/{{ .K8sSchemaVersion }}/",
				BundleRoot:          ".",
				BaseDir:             ".",
				UseHelmDocs:         true,
				MarkdownDescription: MarkdownDescriptionKeep,
				Nullable:            NullableAuto,
				BundleStripSchema:   BundleStripSchemaAuto,
			},
		},
		{
			[]string{"--use-helm-docs=false"},
			Config{
				Values:              []string{"values.yaml"},
				Indent:              2,
				Output:              "values.schema.json",
				Draft:               2020,
				K8sSchemaURL:        "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/master/{{ .K8sSchemaVersion }}/",
				BundleRoot:          ".",
				BaseDir:             ".",
				UseHelmDocs:         false,
				MarkdownDescription: MarkdownDescriptionKeep,
				Nullable:            NullableAuto,
				BundleStripSchema:   BundleStripSchemaAuto,
			},
		},
	}

	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			cmd := NewCmd()
			require.NoError(t, cmd.ParseFlags(tt.args))

			cb, err := NewConfigBuilder(cmd)
			require.NoError(t, err)

			conf, err := cb.Build(".")
			assert.NoError(t, err)
			testutil.Equal(t, &tt.conf, conf, "conf")
		})
	}
}

func TestParseFlagsFail(t *testing.T) {
	tests := []struct {
		args   []string
		errStr string
	}{
		{[]string{"--values"}, "flag needs an argument"},
		{[]string{"--draft", "foo"}, "must be an integer"},
		{[]string{"--foo"}, "unknown flag: --foo"},
		{[]string{"--schema-root.additional-properties=123"}, "must be true or false"},
		{[]string{"--bundle=123"}, "must be true or false"},
		{[]string{"--bundle-without-id=123"}, "must be true or false"},
		{[]string{"--bundle-strip-schema=foo"}, "must be one of: auto, keep, drop"},
		{[]string{"--use-helm-docs=123"}, "must be true or false"},
		{[]string{"--recursive=yes"}, "must be true or false"},
		{[]string{"--hidden=yes"}, "must be true or false"},
	}

	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			cmd := NewCmd()
			err := cmd.ParseFlags(tt.args)
			assert.ErrorContains(t, err, tt.errStr)
		})
	}
}

func TestLoadConfig(t *testing.T) {
	tmpFile := testutil.CreateTempFile(t, "config-*.yaml")

	tests := []struct {
		name   string
		config string
		want   Config
	}{
		{
			name: "ValidConfig",
			config: `
values:
  - testdata/empty.yaml
  - testdata/meta.yaml
output: values.schema.json
draft: 2020
indent: 8
bundle: true
bundleRoot: ./
bundleWithoutID: true
bundleStripSchema: drop
useHelmDocs: true
markdownDescription: copy
nullable: none
schemaRoot:
  id: https://example.com/schema
  ref: schema/product.json
  title: Helm Values Schema
  description: Schema for Helm values
  additionalProperties: true
`,
			want: Config{
				Values: []string{
					testutil.PerGOOS{
						Default: `testdata/empty.yaml`,
						Windows: `testdata\empty.yaml`,
					}.String(),
					testutil.PerGOOS{
						Default: `testdata/meta.yaml`,
						Windows: `testdata\meta.yaml`,
					}.String(),
				},
				Output:              "values.schema.json",
				Draft:               2020,
				Indent:              8,
				Bundle:              true,
				BundleRoot:          ".",
				BundleWithoutID:     true,
				UseHelmDocs:         true,
				MarkdownDescription: MarkdownDescriptionCopy,
				Nullable:            NullableNone,
				BundleStripSchema:   BundleStripSchemaDrop,
				K8sSchemaURL:        "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/master/{{ .K8sSchemaVersion }}/",
				BaseDir:             ".",
				SchemaRoot: SchemaRoot{
					Title:                "Helm Values Schema",
					ID:                   "https://example.com/schema",
					Ref:                  "schema/product.json",
					RefReferrer:          ReferrerDir(filepath.Dir(tmpFile.Name())),
					Description:          "Schema for Helm values",
					AdditionalProperties: new(true),
				},
			},
		},
		{
			name:   "EmptyConfig",
			config: `# just a comment`,
			want: Config{
				Values:              []string{"values.yaml"},
				Output:              "values.schema.json",
				Draft:               2020,
				Indent:              2,
				K8sSchemaURL:        "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/master/{{ .K8sSchemaVersion }}/",
				BundleRoot:          ".",
				BaseDir:             ".",
				MarkdownDescription: MarkdownDescriptionKeep,
				Nullable:            NullableAuto,
				BundleStripSchema:   BundleStripSchemaAuto,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// reuse the same file so we can have a predictable name as ref referrer
			testutil.ResetFile(t, tmpFile, []byte(tt.config))

			cmd := NewCmd()
			require.NoError(t, cmd.ParseFlags([]string{"--config=" + tmpFile.Name()}))

			cb, err := NewConfigBuilder(cmd)
			require.NoError(t, err)

			conf, err := cb.Build(".")
			require.NoError(t, err)

			require.NotNil(t, conf)
			testutil.Equal(t, tt.want, *conf, "conf")
		})
	}
}

func TestLoadConfig_Error(t *testing.T) {
	tests := []struct {
		name      string
		config    string
		wantErr   string
		wantErrIs error
	}{
		{
			name: "invalid syntax",
			config: `
values: "invalid" "syntax"
values:
`,
			wantErr: "parsing config: yaml: line 1: did not find expected key",
		},
		{
			name:    "invalid value for type",
			config:  `draft: "invalid"`,
			wantErr: "parsing config: yaml: unmarshal errors:\n  line 1: cannot unmarshal !!str `invalid` into int",
		},
		{
			name:      "missing file",
			config:    "",
			wantErr:   "load config file nonexistent.yaml: open nonexistent.yaml: ",
			wantErrIs: os.ErrNotExist,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var configFilePath string
			if tt.config != "" {
				configFilePath = testutil.WriteTempFile(t, "config-*.yaml", []byte(tt.config)).Name()
			} else {
				configFilePath = "nonexistent.yaml"
			}
			cmd := NewCmd()
			require.NoError(t, cmd.ParseFlags([]string{"--config=" + configFilePath}))

			cb, err := NewConfigBuilder(cmd)
			require.NoError(t, err)
			_, err = cb.Build(".")

			require.ErrorContains(t, err, tt.wantErr)
			if tt.wantErrIs != nil {
				require.ErrorIs(t, err, tt.wantErrIs)
			}
		})
	}
}

func TestLoadConfig_LoadFlagError(t *testing.T) {
	failConfigFlagLoad = true
	defer func() { failConfigFlagLoad = false }()

	cmd := NewCmd()
	_, err := NewConfigBuilder(cmd)
	assert.ErrorContains(t, err, "load flags: ")
}

func TestExecute_LoadFlagError(t *testing.T) {
	failConfigFlagLoad = true
	defer func() { failConfigFlagLoad = false }()

	for _, args := range [][]string{{}, {"lint"}} {
		t.Run(strings.Join(append([]string{"helm schema"}, args...), " "), func(t *testing.T) {
			cmd := NewCmd()
			cmd.SetArgs(args)
			err := cmd.Execute()
			assert.ErrorContains(t, err, "load flags: ")
		})
	}
}

func TestLoadConfig_UnmarshalError(t *testing.T) {
	failConfigUnmarshal = true
	defer func() { failConfigUnmarshal = false }()

	cmd := NewCmd()
	cb, err := NewConfigBuilder(cmd)
	require.NoError(t, err)

	_, err = cb.Build(".")
	assert.ErrorContains(t, err, "parsing config: ")
}

func TestLoadConfig_StructsLoad(t *testing.T) {
	failConfigStructsLoad = true
	defer func() { failConfigStructsLoad = false }()

	cmd := NewCmd()
	cb, err := NewConfigBuilder(cmd)
	require.NoError(t, err)

	_, err = cb.Build(".")
	assert.ErrorContains(t, err, "apply config file: ")
}

func TestLoadConfig_MergeError(t *testing.T) {
	failConfigMerge = true
	defer func() { failConfigMerge = false }()

	cmd := NewCmd()
	cb, err := NewConfigBuilder(cmd)
	require.NoError(t, err)

	_, err = cb.Build(".")
	assert.ErrorContains(t, err, "apply config from flags: ")
}

func TestLoadConfig_SchemaRootRefReferrerConfigError(t *testing.T) {
	failConfigConfigRefReferrerAbs = true
	defer func() { failConfigConfigRefReferrerAbs = false }()

	configFile := testutil.WriteTempFile(t, "config-*.yaml", []byte(`
schemaRoot:
  ref: foo/bar
`))

	cmd := NewCmd()
	require.NoError(t, cmd.ParseFlags([]string{"--config=" + configFile.Name()}))
	cb, err := NewConfigBuilder(cmd)
	require.NoError(t, err)
	_, err = cb.Build(".")
	assert.ErrorContains(t, err, "resolve absolute path of config file: ")
}

func TestLoadConfig_SchemaRootRefReferrerFlagError(t *testing.T) {
	testutil.MakeGetwdFail(t)

	cmd := NewCmd()
	require.NoError(t, cmd.ParseFlags([]string{"--schema-root.ref=foo/bar"}))
	_, err := NewConfigBuilder(cmd)
	assert.ErrorContains(t, err, "resolve current working directory: ")
}

func TestMergeConfig(t *testing.T) {
	tmpFile := testutil.CreateTempFile(t, "config-*.yaml")
	cwd, err := os.Getwd()
	require.NoError(t, err)

	tests := []struct {
		name  string
		file  string
		flags []string
		want  *Config
	}{
		{
			name: "flag overrides files",
			file: `
values: [fileInput.yaml]
output: fileOutput.json
draft: 2020
indent: 4
noAdditionalProperties: true
noDefaultGlobal: true
k8sSchemaURL: fileURL
k8sSchemaVersion: fileVersion
useHelmDocs: true
markdownDescription: copy
nullable: none
bundleStripSchema: keep
schemaRoot:
  id: fileID
  ref: fileRef
  title: fileTitle
  description: fileDescription
  additionalProperties: true
`,
			flags: []string{
				"--values=flagInput.yaml",
				"--output=flagOutput.json",
				"--draft=2019",
				"--indent=8",
				"--no-additional-properties=false",
				"--no-default-global=false",
				"--k8s-schema-url=flagURL",
				"--k8s-schema-version=flagVersion",
				"--use-helm-docs=false",
				"--markdown-description=only",
				"--nullable=all",
				"--bundle-strip-schema=drop",
				"--color=never", // not part of config, so must not affect the result
				"--schema-root.id=flagID",
				"--schema-root.ref=flagRef",
				"--schema-root.title=flagTitle",
				"--schema-root.description=flagDescription",
				"--schema-root.additional-properties=false",
			},
			want: &Config{
				Values:                 []string{"flagInput.yaml"},
				Output:                 "flagOutput.json",
				Draft:                  2019,
				Indent:                 8,
				NoAdditionalProperties: false,
				K8sSchemaURL:           "flagURL",
				BundleRoot:             ".",
				BaseDir:                ".",
				K8sSchemaVersion:       "flagVersion",
				UseHelmDocs:            false,
				MarkdownDescription:    MarkdownDescriptionOnly,
				Nullable:               NullableAll,
				BundleStripSchema:      BundleStripSchemaDrop,
				SchemaRoot: SchemaRoot{
					ID:                   "flagID",
					Ref:                  "flagRef",
					RefReferrer:          ReferrerDir(cwd),
					Title:                "flagTitle",
					Description:          "flagDescription",
					AdditionalProperties: new(false),
				},
			},
		},
		{
			name: "file overrides defaults",
			file: `
values: [fileInput.yaml]
output: fileOutput.json
draft: 2020
indent: 8
noAdditionalProperties: true
noDefaultGlobal: true
k8sSchemaURL: fileURL
k8sSchemaVersion: fileVersion
useHelmDocs: true
markdownDescription: copy
nullable: none
bundleStripSchema: keep
schemaRoot:
  id: fileID
  ref: fileRef
  title: fileTitle
  description: fileDescription
  additionalProperties: true
`,
			flags: []string{},
			want: &Config{
				Values:                 []string{"fileInput.yaml"},
				Output:                 "fileOutput.json",
				Draft:                  2020,
				Indent:                 8,
				K8sSchemaURL:           "fileURL",
				BundleRoot:             ".",
				BaseDir:                ".",
				K8sSchemaVersion:       "fileVersion",
				NoAdditionalProperties: true,
				NoDefaultGlobal:        true,
				UseHelmDocs:            true,
				MarkdownDescription:    MarkdownDescriptionCopy,
				Nullable:               NullableNone,
				BundleStripSchema:      BundleStripSchemaKeep,
				SchemaRoot: SchemaRoot{
					ID:                   "fileID",
					Ref:                  "fileRef",
					RefReferrer:          ReferrerDir(filepath.Dir(tmpFile.Name())),
					Title:                "fileTitle",
					Description:          "fileDescription",
					AdditionalProperties: new(true),
				},
			},
		},
		{
			name: "flag partial overrides file",
			file: `
values: [fileInput.yaml]
output: fileOutput.json
draft: 2020
indent: 4
noAdditionalProperties: true
noDefaultGlobal: true
k8sSchemaURL: fileURL
k8sSchemaVersion: fileVersion
useHelmDocs: true
markdownDescription: copy
nullable: none
bundleStripSchema: keep
schemaRoot:
  id: fileID
  ref: fileRef
  title: fileTitle
  description: fileDescription
  additionalProperties: true
`,
			flags: []string{
				"--output=flagOutput.json",
			},
			want: &Config{
				Values:                 []string{"fileInput.yaml"},
				Output:                 "flagOutput.json",
				Draft:                  2020,
				Indent:                 4,
				K8sSchemaURL:           "fileURL",
				BundleRoot:             ".",
				BaseDir:                ".",
				K8sSchemaVersion:       "fileVersion",
				NoAdditionalProperties: true,
				NoDefaultGlobal:        true,
				UseHelmDocs:            true,
				MarkdownDescription:    MarkdownDescriptionCopy,
				Nullable:               NullableNone,
				BundleStripSchema:      BundleStripSchemaKeep,
				SchemaRoot: SchemaRoot{
					ID:                   "fileID",
					Ref:                  "fileRef",
					RefReferrer:          ReferrerDir(filepath.Dir(tmpFile.Name())),
					Title:                "fileTitle",
					Description:          "fileDescription",
					AdditionalProperties: new(true),
				},
			},
		},
		{
			name: "flag overrides empty file",
			file: "",
			flags: []string{
				"--values=flagInput.yaml",
				"--output=flagOutput.json",
				"--draft=2019",
				"--indent=8",
				"--no-additional-properties=false",
				"--no-default-global=false",
				"--k8s-schema-url=flagURL",
				"--k8s-schema-version=flagVersion",
				"--use-helm-docs=true",
				"--markdown-description=only",
				"--nullable=none",
				"--bundle-strip-schema=keep",
				"--schema-root.id=flagID",
				"--schema-root.ref=flagRef",
				"--schema-root.title=flagTitle",
				"--schema-root.description=flagDescription",
				"--schema-root.additional-properties=false",
			},
			want: &Config{
				Values:              []string{"flagInput.yaml"},
				Output:              "flagOutput.json",
				Draft:               2019,
				Indent:              8,
				K8sSchemaURL:        "flagURL",
				BundleRoot:          ".",
				BaseDir:             ".",
				K8sSchemaVersion:    "flagVersion",
				UseHelmDocs:         true,
				MarkdownDescription: MarkdownDescriptionOnly,
				Nullable:            NullableNone,
				BundleStripSchema:   BundleStripSchemaKeep,
				SchemaRoot: SchemaRoot{
					ID:                   "flagID",
					Ref:                  "flagRef",
					RefReferrer:          ReferrerDir(cwd),
					Title:                "flagTitle",
					Description:          "flagDescription",
					AdditionalProperties: new(false),
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.ResetFile(t, tmpFile, []byte(tt.file))

			cmd := NewCmd()
			require.NoError(t, cmd.ParseFlags(append(tt.flags, "--config="+tmpFile.Name())))

			cb, err := NewConfigBuilder(cmd)
			require.NoError(t, err)

			conf, err := cb.Build(".")
			require.NoError(t, err)

			testutil.Equal(t, tt.want, conf, "conf")
		})
	}
}

func TestBuildConfig_SchemaRootPatternProperties(t *testing.T) {
	tests := []struct {
		name    string
		config  string
		want    string
		wantErr string
	}{
		{
			name:   "empty schema",
			config: `{noAdditionalProperties: true, schemaRoot: {patternProperties: {"^\\.": {}}}}`,
			want:   `{"^\\.": {}}`,
		},
		{
			name:   "boolean schema",
			config: `{noAdditionalProperties: true, schemaRoot: {patternProperties: {"^x-": true}}}`,
			want:   `{"^x-": true}`,
		},
		{
			name:   "nested schema",
			config: `{noAdditionalProperties: true, schemaRoot: {patternProperties: {"^x-": {type: object, properties: {foo: {type: string}}}}}}`,
			want: `{"^x-": {
				"type": "object",
				"properties": {"foo": {"type": "string"}},
				"additionalProperties": false
			}}`,
		},
		{
			name:   "ref relative to config file",
			config: `{noAdditionalProperties: true, bundle: true, bundleWithoutID: true, schemaRoot: {patternProperties: {"^x-": {$ref: ./sub.schema.json}}}}`,
			want:   `{"^x-": {"$ref": "#/$defs/sub.schema.json"}}`,
		},
		{
			name:    "invalid schema",
			config:  `{noAdditionalProperties: true, schemaRoot: {patternProperties: {"^x-": {type: foobar}}}}`,
			wantErr: "parsing config",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			write := func(name, content string) {
				require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
			}
			write("values.yaml", "foo: bar\n")
			write("sub.schema.json", `{"type": "string"}`)
			write(".schema.yaml", tt.config)

			cb, err := NewConfigBuilder(NewCmd())
			require.NoError(t, err)
			conf, err := cb.Build(dir)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.NoError(t, GenerateJsonSchema(contextWithTestLogger(t), conf))

			got, err := os.ReadFile(conf.Output)
			require.NoError(t, err)
			var schema struct {
				AdditionalProperties any            `json:"additionalProperties"`
				PatternProperties    jsontext.Value `json:"patternProperties"`
			}
			require.NoError(t, json.Unmarshal(got, &schema))
			assert.Equal(t, false, schema.AdditionalProperties)
			assert.JSONEq(t, tt.want, string(schema.PatternProperties))
		})
	}
}

func TestConfigClone(t *testing.T) {
	before := &Config{
		Values: []string{"foo"},
		SchemaRoot: SchemaRoot{
			AdditionalProperties: new(true),
			PatternProperties:    omap.New[string, *Schema](0),
		},
	}

	after := before.Clone()

	assert.NotSame(t, &before.Values[0], &after.Values[0], "values")
	assert.NotSame(t, before.SchemaRoot.AdditionalProperties, after.SchemaRoot.AdditionalProperties, "schemaRoot.additionalProperties")
	assert.NotSame(t, before.SchemaRoot.PatternProperties, after.SchemaRoot.PatternProperties, "schemaRoot.patternProperties")
}

func TestRegisterParseArgsFlags(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want ParseArgsOptions
	}{
		{
			name: "defaults",
			args: []string{},
			want: ParseArgsOptions{RecursiveMarkers: []string{"Chart.yaml"}},
		},
		{
			name: "all set",
			args: []string{"--recursive", "--recursive-markers=foo,bar", "--hidden", "--exclude=node_modules,tmp-*"},
			want: ParseArgsOptions{
				Recursive:        true,
				RecursiveMarkers: []string{"foo", "bar"},
				Hidden:           true,
				Exclude:          []string{"node_modules", "tmp-*"},
			},
		},
		{
			name: "short flags",
			args: []string{"-rH"},
			want: ParseArgsOptions{
				Recursive:        true,
				RecursiveMarkers: []string{"Chart.yaml"},
				Hidden:           true,
			},
		},
		{
			name: "empty markers",
			args: []string{"--recursive-markers="},
			want: ParseArgsOptions{RecursiveMarkers: []string{}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
			var opts ParseArgsOptions
			registerParseArgsFlags(fs, &opts)
			require.NoError(t, fs.Parse(tt.args))
			testutil.Equal(t, tt.want, opts)
		})
	}
}

func TestConfigureLogger(t *testing.T) {
	t.Run("no logger", func(t *testing.T) {
		require.NotPanics(t, func() { configureLogger(NewCmd()) })
	})
	t.Run("wrong handler", func(t *testing.T) {
		logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
		ctx := clilog.WithContext(context.Background(), logger)
		cmd := NewCmd()
		cmd.SetContext(ctx)
		require.NotPanics(t, func() { configureLogger(cmd) })
	})

	tests := []struct {
		name       string
		args       []string
		forceColor string
		wantLevel  slog.Level
		wantGroup  bool
		wantColor  bool
	}{
		{name: "defaults", args: []string{}, wantLevel: slog.LevelInfo, wantGroup: false},
		{name: "verbose", args: []string{"--verbose"}, wantLevel: slog.LevelDebug, wantGroup: true},
		{name: "quiet", args: []string{"--quiet"}, wantLevel: slog.LevelError, wantGroup: false},
		{name: "both", args: []string{"--verbose", "--quiet"}, wantLevel: slog.LevelError, wantGroup: false},
		{name: "color auto", args: []string{"--color=auto"}, forceColor: "1", wantLevel: slog.LevelInfo, wantColor: true},
		{name: "color always", args: []string{"--color=always"}, wantLevel: slog.LevelInfo, wantColor: true},
		{name: "color never", args: []string{"--color=never"}, forceColor: "1", wantLevel: slog.LevelInfo, wantColor: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("NO_COLOR", "")
			t.Setenv("FORCE_COLOR", test.forceColor)
			t.Setenv("TERM", "dumb") // make "auto" deterministic: no color unless FORCE_COLOR
			t.Setenv("CI", "")

			handler := clilog.NewHandler(nil, &clilog.HandlerOptions{Color: !test.wantColor, Hyperlinks: true})
			logger := slog.New(handler)
			ctx := clilog.WithContext(context.Background(), logger)
			cmd := NewCmd()
			cmd.SetContext(ctx)
			require.NoError(t, cmd.ParseFlags(test.args))
			configureLogger(cmd)

			assert.Equal(t, test.wantLevel, handler.Level())
			assert.Equal(t, test.wantGroup, handler.Group())
			assert.Equal(t, test.wantColor, handler.Color())
			assert.Equal(t, test.wantColor, handler.Hyperlinks(), "hyperlinks are disabled with color")
		})
	}
}

func TestConfigBuilder_PerChartConfig(t *testing.T) {
	dir := testutil.CreateTempDir(t, "schema-charts-*")
	chartA := filepath.Join(dir, "chart-a")
	chartB := filepath.Join(dir, "chart-b")
	require.NoError(t, os.MkdirAll(chartA, 0o755))
	require.NoError(t, os.MkdirAll(chartB, 0o755))

	// Config in the parent dir must not be applied to the charts
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".schema.yaml"), []byte("output: parent.json\ndraft: 7\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(chartA, ".schema.yaml"), []byte("output: chart-a.json\n"), 0o644))
	sharedConfig := filepath.Join(dir, "shared.yaml")
	require.NoError(t, os.WriteFile(sharedConfig, []byte("output: shared.json\n"), 0o644))

	tests := []struct {
		name           string
		flags          []string
		dir            string
		wantConfigPath string
		wantOutput     string
		wantDraft      int
	}{
		{
			name:           "chart with own config",
			dir:            chartA,
			wantConfigPath: filepath.Join(chartA, ".schema.yaml"),
			wantOutput:     "chart-a.json",
			wantDraft:      2020,
		},
		{
			name:           "chart without config uses defaults",
			dir:            chartB,
			wantConfigPath: filepath.Join(chartB, ".schema.yaml"),
			wantOutput:     "values.schema.json",
			wantDraft:      2020,
		},
		{
			name:           "flags override chart config",
			flags:          []string{"--output=flag.json"},
			dir:            chartA,
			wantConfigPath: filepath.Join(chartA, ".schema.yaml"),
			wantOutput:     "flag.json",
			wantDraft:      2020,
		},
		{
			name:           "explicit config replaces chart config",
			flags:          []string{"--config=" + sharedConfig},
			dir:            chartA,
			wantConfigPath: sharedConfig,
			wantOutput:     "shared.json",
			wantDraft:      2020,
		},
		{
			name:           "explicit config used for chart without config",
			flags:          []string{"--config=" + sharedConfig},
			dir:            chartB,
			wantConfigPath: sharedConfig,
			wantOutput:     "shared.json",
			wantDraft:      2020,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := NewCmd()
			require.NoError(t, cmd.ParseFlags(tt.flags))

			cb, err := NewConfigBuilder(cmd)
			require.NoError(t, err)

			testutil.Equal(t, tt.wantConfigPath, cb.ConfigPath(tt.dir), "config path")

			config, err := cb.Build(tt.dir)
			require.NoError(t, err)
			// Output is relative to the chart dir
			testutil.Equal(t, filepath.Join(tt.dir, tt.wantOutput), config.Output, "output")
			testutil.Equal(t, tt.wantDraft, config.Draft, "draft")
		})
	}
}

func TestConfigBuilder_ExplicitConfigMustExist(t *testing.T) {
	dir := testutil.CreateTempDir(t, "schema-charts-*")

	cmd := NewCmd()
	require.NoError(t, cmd.ParseFlags([]string{"--config=" + filepath.Join(dir, "does-not-exist.yaml")}))

	cb, err := NewConfigBuilder(cmd)
	require.NoError(t, err)

	_, err = cb.Build(dir)
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestConfigFile_ChartSearchOptionsAreUnknown(t *testing.T) {
	// The chart search options are CLI-only, so they must be reported by "helm schema lint"
	configFile := testutil.WriteTempFile(t, "config-*.yaml", []byte(`
recursive: true
recursiveMarkers: [Chart.yaml]
hidden: true
exclude: [node_modules]
`))

	warnings, err := lintConfigUnknownFields(configFile.Name())
	require.NoError(t, err)
	testutil.Equal(t, []string{
		"line 2: field recursive is not a known config field",
		"line 3: field recursiveMarkers is not a known config field",
		"line 4: field hidden is not a known config field",
		"line 5: field exclude is not a known config field",
	}, warnings)
}

func TestMarkdownDescription(t *testing.T) {
	t.Run("set ok", func(t *testing.T) {
		var val MarkdownDescription
		require.NoError(t, val.Set(" DROP "))
		require.Equal(t, MarkdownDescriptionDrop, val)
	})
	t.Run("set error", func(t *testing.T) {
		var val MarkdownDescription
		require.EqualError(t, val.Set("foo"), "must be one of: keep, copy, only, drop; but got \"foo\"")
	})
	t.Run("marshal", func(t *testing.T) {
		b, err := MarkdownDescriptionDrop.MarshalText()
		require.NoError(t, err)
		require.Equal(t, "drop", string(b))
	})
}

func TestColorMode(t *testing.T) {
	t.Run("set ok", func(t *testing.T) {
		var val ColorMode
		require.NoError(t, val.Set(" NEVER "))
		require.Equal(t, ColorNever, val)
	})
	t.Run("set error", func(t *testing.T) {
		var val ColorMode
		require.EqualError(t, val.Set("foo"), "must be one of: auto, always, never; but got \"foo\"")
	})
	t.Run("enabled", func(t *testing.T) {
		forceColor := func(key string) string {
			if key == "FORCE_COLOR" {
				return "1"
			}
			return ""
		}
		noColor := func(key string) string {
			if key == "NO_COLOR" {
				return "1"
			}
			return ""
		}
		assert.True(t, ColorAlways.Enabled(noColor, 0))
		assert.False(t, ColorNever.Enabled(forceColor, 0))
		assert.True(t, ColorAuto.Enabled(forceColor, 0))
		assert.False(t, ColorAuto.Enabled(noColor, 0))
	})
}

func TestNullableOption(t *testing.T) {
	t.Run("set ok", func(t *testing.T) {
		var val Nullable
		require.NoError(t, val.Set(" ALL "))
		require.Equal(t, NullableAll, val)
	})
	t.Run("set error", func(t *testing.T) {
		var val Nullable
		require.EqualError(t, val.Set("foo"), "must be one of: none, auto, all; but got \"foo\"")
	})
	t.Run("marshal", func(t *testing.T) {
		b, err := NullableAll.MarshalText()
		require.NoError(t, err)
		require.Equal(t, "all", string(b))
	})
}

func TestBundleStripSchemaOption(t *testing.T) {
	t.Run("set ok", func(t *testing.T) {
		var val BundleStripSchema
		require.NoError(t, val.Set(" DROP "))
		require.Equal(t, BundleStripSchemaDrop, val)
	})
	t.Run("set error", func(t *testing.T) {
		var val BundleStripSchema
		require.EqualError(t, val.Set("foo"), "must be one of: auto, keep, drop; but got \"foo\"")
	})
	t.Run("marshal", func(t *testing.T) {
		b, err := BundleStripSchemaKeep.MarshalText()
		require.NoError(t, err)
		require.Equal(t, "keep", string(b))
	})
}

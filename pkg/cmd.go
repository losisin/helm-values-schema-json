package pkg

import (
	"cmp"
	"context"
	"encoding"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/knadh/koanf/providers/posflag"
	"github.com/knadh/koanf/providers/structs"
	"github.com/knadh/koanf/v2"
	"github.com/losisin/helm-values-schema-json/v3/internal/clilog"
	"github.com/losisin/helm-values-schema-json/v3/internal/omap"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"go.yaml.in/yaml/v3"
)

// ErrExit is a sentinel error, meaning "the called function already printed
// the error to the user, no need to show it again. Just exit with non-zero"
var ErrExit = errors.New("exit")

func NewCmd() *cobra.Command {
	var argsOpts ParseArgsOptions
	cmd := &cobra.Command{
		Use:  "helm [directory]",
		Args: cobra.ArbitraryArgs,
		Example: `  # Reads values.yaml and outputs to values.schema.json
  helm schema

  # Reads ./my-chart/values.yaml and outputs to ./my-chart/values.schema.json
  helm schema ./my-chart

  # Run on multiple chart directories
  helm schema ./my-first-chart ./my-second-chart

  # Reads from other-values.yaml (only) and outputs to values.schema.json
  helm schema -f other-values.yaml

  # Reads from ./my-chart/other-values.yaml (only) and outputs to ./my-chart/values.schema.json
  helm schema ./my-chart -f other-values.yaml

  # Reads from multiple files, either comma-separated or use flag multiple times
  helm schema -f values_1.yaml,values_2.yaml
  helm schema -f values_1.yaml -f values_2.yaml

  # Run in all subdirectories containing a Chart.yaml file,
  # using .schema.yaml relative to each chart.
  helm schema --recursive ./my-charts
  helm schema -r ./my-charts

  # Run in subdirectories, but use the same custom config instead for all charts.
  helm schema --recursive ./my-charts --config ./some-dir/shared.schema.yaml
  helm schema -r ./my-charts --config ./some-dir/shared.schema.yaml

  # Skip directories by name when using '--recursive'
  helm schema -r ./my-charts --exclude node_modules --exclude "tmp-*"

  # Bundle schemas mentioned by one of these comment formats:
  #   myField: {} # @schema $ref: file://some/file/relative/to/values/file
  #   myField: {} # @schema $ref: some/file/relative/to/values/file
  #   myField: {} # @schema $ref: https://example.com/schema.json
  helm schema --bundle

  # Use descriptions from helm-docs
  # https://github.com/norwoodj/helm-docs
  helm schema --use-helm-docs`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cb, err := NewConfigBuilder(cmd)
			if err != nil {
				return err
			}
			dirs, err := ParseArgs(args, argsOpts)
			if err != nil {
				return err
			}
			multipleCharts := argsOpts.Recursive || len(dirs) > 1
			return GenerateForCharts(cmd.Context(), dirs, cb, multipleCharts, NewDefaultHTTPCache())
		},
		SilenceErrors: true,
		SilenceUsage:  true,

		Annotations: map[string]string{
			cobra.CommandDisplayNameAnnotation: "helm schema",
		},

		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			configureLogger(cmd)
		},
	}

	versionCmd := &cobra.Command{
		Use:   "version",
		Short: "version for helm schema",
		RunE: func(cmd *cobra.Command, args []string) error {
			version := cmp.Or(cmd.Root().Version, "(unset)")
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "%s version %s\n", cmd.Root().DisplayName(), version)
			return err
		},
	}
	cmd.AddCommand(versionCmd)
	cmd.AddCommand(newLintCmd())
	cmd.AddCommand(newBundleCmd())

	cmd.PersistentFlags().String("config", DefaultConfigFileName, "Config file for setting defaults.\nWhen not set, each chart directory uses its own '"+DefaultConfigFileName+"' file, if it exists.\nWhen set, the same config file is used for all chart directories.")
	cmd.PersistentFlags().BoolP("verbose", "v", false, "Show more information in log output (all logs, including debug logs)")
	cmd.PersistentFlags().BoolP("quiet", "q", false, "Show less information in log output (error logs only)")
	cmd.PersistentFlags().Var(new(ColorAuto), "color", "Show colored terminal output. One of: auto, always, never")

	cmd.Flags().StringSliceP("values", "f", DefaultConfig.Values, "One or more YAML files as inputs. Use comma-separated list or supply flag multiple times")
	cmd.Flags().StringP("output", "o", DefaultConfig.Output, "Output file path")
	cmd.Flags().Int("draft", DefaultConfig.Draft, "Draft version (4, 6, 7, 2019, or 2020)")
	cmd.Flags().Bool("no-additional-properties", false, "Default additionalProperties to false for all objects in the schema, or unevaluatedProperties where properties also come from a $ref or allOf")
	cmd.Flags().Bool("no-default-global", false, "Disable automatic injection of 'global' property when schema root does not allow it")

	registerParseArgsFlags(cmd.Flags(), &argsOpts)

	cmd.Flags().Bool("bundle", false, "Bundle referenced ($ref) subschemas into a single file inside $defs")
	registerSharedFlags(cmd.Flags())

	cmd.Flags().Bool("use-helm-docs", false, "Read description from https://github.com/norwoodj/helm-docs comments")
	markdownDescription := DefaultConfig.MarkdownDescription // don't want to update the default
	cmd.Flags().Var(&markdownDescription, "markdown-description", "Change markdownDescription behavior.\n"+
		"- \"keep\" makes no changes, keeping explicit 'markdownDescription' intact.\n"+
		"- \"copy\" reuses 'description' as 'markdownDescription' when unset.\n"+
		"- \"only\" same as \"copy\", but also remove 'description'.\n"+
		"- \"drop\" remove all 'markdownDescription' from final schema.\n")
	nullable := DefaultConfig.Nullable // don't want to update the default
	cmd.Flags().Var(&nullable, "nullable", "Change nullable behavior. Explicit '# @schema nullable: true/false' is always kept intact.\n"+
		"- \"none\" makes no changes, keeping explicit 'nullable' intact.\n"+
		"- \"auto\" apply nullable to keys that Helm deletes when set to null.\n"+
		"- \"all\" make all object properties nullable by default.\n")

	// Nested SchemaRoot flags
	cmd.Flags().String("schema-root.id", "", "JSON schema ID")
	cmd.Flags().String("schema-root.ref", "", "JSON schema URI reference. Relative to current working directory when using \"-bundle true\".")
	cmd.Flags().String("schema-root.title", "", "JSON schema title")
	cmd.Flags().String("schema-root.description", "", "JSON schema description")
	cmd.Flags().Bool("schema-root.additional-properties", false, "Allow additional properties")

	return cmd
}

func configureLogger(cmd *cobra.Command) {
	ctx := cmp.Or(cmd.Context(), context.Background())
	handler, ok := clilog.FromContext(ctx).Handler().(*clilog.Handler)
	if !ok {
		return
	}
	// ignore errors, as these flags were already parsed by now
	verbose, _ := cmd.Flags().GetBool("verbose")
	quiet, _ := cmd.Flags().GetBool("quiet")
	color := *cmd.Flag("color").Value.(*ColorMode)
	colorEnabled := color.Enabled(os.Getenv, os.Stderr.Fd())
	handler.SetColor(colorEnabled)
	// Users who turn off color expect plain text, without hyperlinks either
	handler.SetHyperlinks(handler.Hyperlinks() && colorEnabled)
	handler.SetGroup(verbose && !quiet)
	if quiet {
		handler.SetLevel(slog.LevelError)
	} else if verbose {
		handler.SetLevel(slog.LevelDebug)
	}
}

// Flags are only used in testing to achieve better test coverage
var (
	failConfigFlagLoad             bool
	failConfigUnmarshal            bool
	failConfigConfigRefReferrerAbs bool
	failConfigStructsLoad          bool
	failConfigMerge                bool
)

// ConfigBuilder builds a [Config] per chart directory.
//
// Each chart loads exactly one config file, with the following precedence (lowest to highest):
//
//  1. [DefaultConfig]
//  2. The config file: either "<chart>/.schema.yaml", or the file from "--config" for all charts
//  3. Explicitly set CLI flags
//
// Config files are never merged with each other.
type ConfigBuilder struct {
	configPath       string
	configExplicit   bool
	flags            *koanf.Koanf
	flagsRefReferrer Referrer
}

// NewConfigBuilder parses the CLI flags of the command. Config files are
// loaded later, per chart directory, in [ConfigBuilder.Build].
func NewConfigBuilder(cmd *cobra.Command) (*ConfigBuilder, error) {
	configFlag := cmd.Flag("config")
	b := &ConfigBuilder{
		configPath:     configFlag.Value.String(),
		configExplicit: configFlag.Changed,
		flags:          koanf.New("."),
	}
	if err := b.loadFlags(cmd); err != nil {
		return nil, err
	}
	return b, nil
}

// ConfigPath returns the config file path to use for the given chart directory.
//
// When "--config" is set, then the same file is used for all charts.
// Otherwise each chart uses its own config file, e.g "my-chart/.schema.yaml".
func (b *ConfigBuilder) ConfigPath(dir string) string {
	if b.configExplicit {
		return b.configPath
	}
	return filepath.Join(dir, b.configPath)
}

// Build returns the config for the given chart directory.
//
// Relative file paths in the returned config, such as "--values" and "--output",
// are resolved against the chart directory, see [Config.rebasePaths].
func (b *ConfigBuilder) Build(dir string) (*Config, error) {
	configPath := b.ConfigPath(dir)

	// The file is only required to exist when the user explicitly asked for it
	fileConfig, fileRefReferrer, err := loadConfigFile(configPath, b.configExplicit)
	if err != nil {
		return nil, err
	}

	k := koanf.New(".")
	if err := k.Load(structs.Provider(fileConfig, "koanf"), nil); err != nil || failConfigStructsLoad {
		// This "structs.Provider" will never fail, so we have to induce a fake failure via [failConfigStructsLoad]
		return nil, fmt.Errorf("apply config file: %w", err)
	}
	if err := k.Merge(b.flags); err != nil || failConfigMerge {
		// This "k.Merge" will never fail, so we have to induce a fake failure via [failConfigMerge]
		return nil, fmt.Errorf("apply config from flags: %w", err)
	}

	refReferrer := fileRefReferrer
	if b.flagsRefReferrer != (Referrer{}) {
		refReferrer = b.flagsRefReferrer
	}
	config, err := unmarshalKoanfConfig(k, refReferrer)
	if err != nil {
		return nil, err
	}
	config.SchemaRoot.PatternProperties = fileConfig.SchemaRoot.PatternProperties
	config.rebasePaths(dir)
	return config, nil
}

// loadConfigFile reads the config file on top of [DefaultConfig].
// A missing file results in the default config, unless the file is required.
func loadConfigFile(configPath string, required bool) (Config, Referrer, error) {
	config := DefaultConfig.Clone()
	content, err := os.ReadFile(filepath.Clean(configPath))
	switch {
	case err == nil:
		if err := yaml.Unmarshal(content, &config); err != nil {
			return Config{}, Referrer{}, fmt.Errorf("load config file %s: parsing config: %w", configPath, err)
		}
	case !os.IsNotExist(err) || required:
		return Config{}, Referrer{}, fmt.Errorf("load config file %s: %w", configPath, err)
	}

	refReferrer, err := getConfigRefReferrer(&config, configPath)
	if err != nil {
		return Config{}, Referrer{}, fmt.Errorf("load config file %s: %w", configPath, err)
	}
	for sub := range config.SchemaRoot.PatternProperties.Values() {
		sub.SetReferrer(refReferrer)
	}
	return config, refReferrer, nil
}

func (b *ConfigBuilder) loadFlags(cmd *cobra.Command) error {
	if err := b.flags.Load(posflag.ProviderWithFlag(cmd.Flags(), ".", b.flags, func(f *pflag.Flag) (string, any) {
		if !f.Changed {
			// ignore flags that are not explicitly set
			// this allows fields to override the file configs properly
			return "", nil
		}

		return f.Name, posflag.FlagVal(cmd.Flags(), f)
	}), nil); err != nil || failConfigFlagLoad {
		// The [posflag] provider can't fail, so we have to induce a fake failure via [failConfigFlagLoad]
		return fmt.Errorf("load flags: %w", err)
	}

	// The schema-root.ref flag is only registered on the generate command, so it
	// may be absent on subcommands such as "lint".
	if f := cmd.Flag(schemaRootRefKey); f != nil && f.Changed {
		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("resolve current working directory: %w", err)
		}
		b.flagsRefReferrer = ReferrerDir(cwd)
	}

	return nil
}

func getConfigRefReferrer(config *Config, configPath string) (Referrer, error) {
	// Only set referrer if there is something that can contain a ref.
	// No need to specify the referrer otherwise
	if config.SchemaRoot.Ref != "" || !config.SchemaRoot.PatternProperties.IsZero() {
		configAbsPath, err := filepath.Abs(configPath)
		if err != nil || failConfigConfigRefReferrerAbs {
			// [filepath.Abs] can't fail here because we already loaded the config file,
			// so resolving its absolute position is guaranteed to also work
			// (except for a race condition, but that's super tricky to test for)
			return Referrer{}, fmt.Errorf("resolve absolute path of config file: %w", err)
		}
		return ReferrerDir(filepath.Dir(configAbsPath)), nil
	}
	return Referrer{}, nil
}

func unmarshalKoanfConfig(k *koanf.Koanf, referrer Referrer) (*Config, error) {
	var config Config
	if err := k.Unmarshal("", &config); err != nil || failConfigUnmarshal {
		// This "k.Unmarshal" will never fail, so we have to induce a fake failure via [failConfigUnmarshal]
		return nil, fmt.Errorf("parsing config: %w", err)
	}
	config.SchemaRoot.RefReferrer = referrer
	return &config, nil
}

const DefaultConfigFileName = ".schema.yaml"

var DefaultConfig = Config{
	Values:              []string{"values.yaml"},
	Output:              "values.schema.json",
	Draft:               2020,
	Indent:              2,
	MarkdownDescription: MarkdownDescriptionKeep,
	Nullable:            NullableAuto,

	BundleStripSchema: BundleStripSchemaAuto,

	K8sSchemaURL: "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/master/{{ .K8sSchemaVersion }}/",
}

// Save values of parsed flags in Config
type Config struct {
	Values                 []string `yaml:"values" koanf:"values"`
	Output                 string   `yaml:"output" koanf:"output"`
	Draft                  int      `yaml:"draft" koanf:"draft"`
	Indent                 int      `yaml:"indent" koanf:"indent"`
	NoAdditionalProperties bool     `yaml:"noAdditionalProperties" koanf:"no-additional-properties"`
	NoDefaultGlobal        bool     `yaml:"noDefaultGlobal" koanf:"no-default-global"`

	Bundle            bool              `yaml:"bundle" koanf:"bundle"`
	BundleRoot        string            `yaml:"bundleRoot" koanf:"bundle-root"`
	BundleWithoutID   bool              `yaml:"bundleWithoutID" koanf:"bundle-without-id"`
	BundleCacheMin    string            `yaml:"bundleCacheMin" koanf:"bundle-cache-min"`
	BundleStripSchema BundleStripSchema `yaml:"bundleStripSchema" koanf:"bundle-strip-schema"`

	K8sSchemaURL     string `yaml:"k8sSchemaURL" koanf:"k8s-schema-url"`
	K8sSchemaVersion string `yaml:"k8sSchemaVersion" koanf:"k8s-schema-version"`

	UseHelmDocs         bool                `yaml:"useHelmDocs" koanf:"use-helm-docs"`
	MarkdownDescription MarkdownDescription `yaml:"markdownDescription" koanf:"markdown-description"`
	Nullable            Nullable            `yaml:"nullable" koanf:"nullable"`

	SchemaRoot SchemaRoot `yaml:"schemaRoot" koanf:"schema-root"`

	// BaseDir is the directory that relative paths are resolved against,
	// set by [Config.rebasePaths]. Used as referrer for values read from stdin.
	// Defaults to the current working directory.
	BaseDir string `yaml:"-" koanf:"-"`
}

// rebasePaths makes the relative file paths in the config relative to the
// given directory, instead of the current working directory.
//
// Equivalent to calling [os.Chdir] without changing
// the process's working directory.
func (c *Config) rebasePaths(dir string) {
	values := make([]string, len(c.Values))
	for i, v := range c.Values {
		values[i] = resolvePath(dir, v)
	}
	c.Values = values
	c.Output = resolvePath(dir, c.Output)
	c.BundleRoot = resolvePath(dir, cmp.Or(c.BundleRoot, "."))
	c.BaseDir = dir
}

// resolvePath makes a relative path relative to the given directory.
// Paths not relative to the working directory, and "-" (stdin/stdout), are returned as-is.
func resolvePath(dir, p string) string {
	if p == "-" || !isWorkingDirRelative(p) {
		return p
	}
	return filepath.Join(dir, p)
}

// isWorkingDirRelative reports whether the path is relative to the current working directory.
//
// Paths are not relative when they start with a path separator ("/foo", or "\foo"
// on Windows which is relative to the current drive's root), or when they have a
// volume name on Windows ("C:\foo", or "C:foo" which is relative to drive C's own
// working directory).
func isWorkingDirRelative(p string) bool {
	isRooted := p != "" && os.IsPathSeparator(p[0])
	return !isRooted && filepath.VolumeName(p) == ""
}

func (c Config) Clone() Config {
	c.Values = slices.Clone(c.Values)
	c.SchemaRoot = c.SchemaRoot.Clone()
	return c
}

const schemaRootRefKey = "schema-root.ref"

// SchemaRoot struct defines root object of schema
type SchemaRoot struct {
	ID                   string   `yaml:"id" koanf:"id"`
	Ref                  string   `yaml:"ref" koanf:"ref"`
	RefReferrer          Referrer `yaml:"-" koanf:"-"`
	Title                string   `yaml:"title" koanf:"title"`
	Description          string   `yaml:"description" koanf:"description"`
	AdditionalProperties *bool    `yaml:"additionalProperties" koanf:"additional-properties"`

	// PatternProperties can only be set in the config file. It is not passed through
	// koanf, as the patterns may contain koanf's key delimiter.
	PatternProperties *omap.Map[string, *Schema] `yaml:"patternProperties" koanf:"-"`
}

func (s SchemaRoot) Clone() SchemaRoot {
	if s.AdditionalProperties != nil {
		s.AdditionalProperties = new(*s.AdditionalProperties)
	}
	s.PatternProperties = s.PatternProperties.Clone()
	return s
}

type MarkdownDescription string

const (
	// Don't change anything. Keep explicit '# @schema markdownDescription: ...'
	MarkdownDescriptionKeep MarkdownDescription = "keep"
	// Copy 'description' into 'markdownDescription' where empty
	MarkdownDescriptionCopy MarkdownDescription = "copy"
	// Copy 'description' into 'markdownDescription' where empty,
	// and then remove the 'description'
	MarkdownDescriptionOnly MarkdownDescription = "only"
	// Drop all 'markdownDescription'
	MarkdownDescriptionDrop MarkdownDescription = "drop"
)

var (
	_ pflag.Value              = new(MarkdownDescription(""))
	_ encoding.TextUnmarshaler = new(MarkdownDescription(""))
	_ encoding.TextMarshaler   = MarkdownDescription("")
	_ encoding.TextAppender    = MarkdownDescription("")
)

// Set implements [pflag.Value].
func (m *MarkdownDescription) Set(text string) error {
	value := MarkdownDescription(strings.ToLower(strings.TrimSpace(text)))
	switch value {
	case MarkdownDescriptionCopy,
		MarkdownDescriptionDrop,
		MarkdownDescriptionKeep,
		MarkdownDescriptionOnly:
		*m = value
		return nil
	default:
		return fmt.Errorf("must be one of: keep, copy, only, drop; but got %q", text)
	}
}

// String implements [pflag.Value].
//
// Shown in help text as default value.
func (m *MarkdownDescription) String() string { return string(*m) }

// Type implements [pflag.Value].
//
// Shown in help text as flag type.
func (m *MarkdownDescription) Type() string { return "enum" }

// UnmarshalText implements [encoding.TextUnmarshaler].
func (m *MarkdownDescription) UnmarshalText(text []byte) error { return m.Set(string(text)) }

// MarshalText implements [encoding.TextMarshaler].
func (m MarkdownDescription) MarshalText() (text []byte, err error) { return m.AppendText(nil) }

// AppendText implements [encoding.TextAppender].
func (m MarkdownDescription) AppendText(b []byte) ([]byte, error) {
	return append(b, string(m)...), nil
}

// Nullable is an enum defining how to turn types nullable in the generated schemas.
type Nullable string

const (
	// Don't change anything. Keep explicit '# @schema nullable: ...'
	NullableNone Nullable = "none"
	// Apply nullable by default on object properties that have a non-null value in the values files,
	// as that is where Helm deletes keys set to null before validating.
	NullableAuto Nullable = "auto"
	// Apply nullable by default on all object properties, including in bundled schemas.
	NullableAll Nullable = "all"
)

var (
	_ pflag.Value              = new(Nullable(""))
	_ encoding.TextUnmarshaler = new(Nullable(""))
	_ encoding.TextMarshaler   = Nullable("")
	_ encoding.TextAppender    = Nullable("")
)

// Set implements [pflag.Value].
func (m *Nullable) Set(text string) error {
	value := Nullable(strings.ToLower(strings.TrimSpace(text)))
	switch value {
	case NullableNone, NullableAuto, NullableAll:
		*m = value
		return nil
	default:
		return fmt.Errorf("must be one of: none, auto, all; but got %q", text)
	}
}

// String implements [pflag.Value].
//
// Shown in help text as default value.
func (m *Nullable) String() string { return string(*m) }

// Type implements [pflag.Value].
//
// Shown in help text as flag type.
func (m *Nullable) Type() string { return "enum" }

// UnmarshalText implements [encoding.TextUnmarshaler].
func (m *Nullable) UnmarshalText(text []byte) error { return m.Set(string(text)) }

// MarshalText implements [encoding.TextMarshaler].
func (m Nullable) MarshalText() (text []byte, err error) { return m.AppendText(nil) }

// AppendText implements [encoding.TextAppender].
func (m Nullable) AppendText(b []byte) ([]byte, error) {
	return append(b, string(m)...), nil
}

// BundleStripSchema is an enum defining when to remove "$schema" from
// subschemas in bundled schemas.
type BundleStripSchema string

const (
	// Remove "$schema" from subschemas when it is redundant or not allowed.
	// That is when the subschema has no "$id", or when it uses the same
	// dialect as its enclosing schema resource.
	BundleStripSchemaAuto BundleStripSchema = "auto"
	// Don't change anything. Keep all "$schema" in subschemas.
	BundleStripSchemaKeep BundleStripSchema = "keep"
	// Remove "$schema" from all subschemas, even when they use a different
	// dialect than the root schema.
	BundleStripSchemaDrop BundleStripSchema = "drop"
)

var (
	_ pflag.Value              = new(BundleStripSchema(""))
	_ encoding.TextUnmarshaler = new(BundleStripSchema(""))
	_ encoding.TextMarshaler   = BundleStripSchema("")
	_ encoding.TextAppender    = BundleStripSchema("")
)

// Set implements [pflag.Value].
func (m *BundleStripSchema) Set(text string) error {
	value := BundleStripSchema(strings.ToLower(strings.TrimSpace(text)))
	switch value {
	case BundleStripSchemaAuto, BundleStripSchemaKeep, BundleStripSchemaDrop:
		*m = value
		return nil
	default:
		return fmt.Errorf("must be one of: auto, keep, drop; but got %q", text)
	}
}

// String implements [pflag.Value].
//
// Shown in help text as default value.
func (m *BundleStripSchema) String() string { return string(*m) }

// Type implements [pflag.Value].
//
// Shown in help text as flag type.
func (m *BundleStripSchema) Type() string { return "enum" }

// UnmarshalText implements [encoding.TextUnmarshaler].
func (m *BundleStripSchema) UnmarshalText(text []byte) error { return m.Set(string(text)) }

// MarshalText implements [encoding.TextMarshaler].
func (m BundleStripSchema) MarshalText() (text []byte, err error) { return m.AppendText(nil) }

// AppendText implements [encoding.TextAppender].
func (m BundleStripSchema) AppendText(b []byte) ([]byte, error) {
	return append(b, string(m)...), nil
}

// ColorMode lets the user choose whether log output is colored, via the --color flag.
type ColorMode string

const (
	// Enable colored output depending on what we can detect that the terminal supports.
	ColorAuto ColorMode = "auto"
	// Always enable colored output.
	ColorAlways ColorMode = "always"
	// Never enable colored output.
	ColorNever ColorMode = "never"
)

var _ pflag.Value = new(ColorMode(""))

// Set implements [pflag.Value].
func (m *ColorMode) Set(text string) error {
	value := ColorMode(strings.ToLower(strings.TrimSpace(text)))
	switch value {
	case ColorAuto, ColorAlways, ColorNever:
		*m = value
		return nil
	default:
		return fmt.Errorf("must be one of: auto, always, never; but got %q", text)
	}
}

// String implements [pflag.Value].
//
// Shown in help text as default value.
func (m *ColorMode) String() string { return string(*m) }

// Type implements [pflag.Value].
//
// Shown in help text as flag type.
func (m *ColorMode) Type() string { return "enum" }

// Enabled resolves the user's choice into [clilog.HandlerOptions.Color]
// for output written to fd. Typically called with [os.Getenv].
func (m ColorMode) Enabled(getenv func(string) string, fd uintptr) bool {
	switch m {
	case ColorAlways:
		return true
	case ColorNever:
		return false
	default:
		return clilog.ShouldColor(getenv, fd)
	}
}

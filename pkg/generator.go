package pkg

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/losisin/helm-values-schema-json/v3/internal/clilog"
	"github.com/losisin/helm-values-schema-json/v3/internal/omap"
	"go.yaml.in/yaml/v3"
)

// GenerateForCharts generates a JSON schema for each chart directory.
//
// When multipleCharts is true, then stdin and stdout are not allowed, as they
// can only be used by a single chart. It should be true when targeting multiple
// charts, or when using "--recursive" even if it only found a single chart.
func GenerateForCharts(ctx context.Context, dirs []string, cb *ConfigBuilder, multipleCharts bool) error {
	start := time.Now()
	// Load and validate all configs first, so mistakes are reported
	// before any schema is written.
	configs := make([]*Config, len(dirs))
	for i, dir := range dirs {
		config, err := cb.Build(dir)
		if err != nil {
			return chartError("load config", dir, multipleCharts, err)
		}
		if err := assertStdioUsage(config, multipleCharts); err != nil {
			return chartError("load config", dir, multipleCharts, err)
		}
		configs[i] = config
	}
	succeededCount := 0
	for i, dir := range dirs {
		if generateForChart(ctx, configs[i], dir, multipleCharts) {
			succeededCount++
		}
	}

	failed := succeededCount != len(dirs)
	if multipleCharts {
		logger := clilog.FromContext(ctx)
		level := slog.LevelInfo
		if failed {
			level = slog.LevelError
		}
		logger.Log(ctx, level,
			fmt.Sprintf("%d of %d schemas generated", succeededCount, len(dirs)),
			"took", time.Since(start))
	}
	if failed {
		return ErrExit
	}
	return nil
}

func assertStdioUsage(config *Config, multipleCharts bool) error {
	if !multipleCharts {
		return nil // allowed
	}
	if slices.Contains(config.Values, "-") {
		return errors.New(`reading values from stdin (--values="-") is not supported when targeting multiple charts or using --recursive`)
	}
	if config.Output == "-" {
		return errors.New(`writing the schema to stdout (--output="-") is not supported when targeting multiple charts or using --recursive`)
	}
	return nil
}

func chartError(action, dir string, multipleCharts bool, err error) error {
	if !shouldShowChartName(dir, multipleCharts) {
		// keep the errors short when not passing any chart directories as arguments.
		return err
	}
	return fmt.Errorf("%s for chart %q: %w", action, dir, err)
}

func generateForChart(ctx context.Context, config *Config, dir string, multipleCharts bool) bool {
	if shouldShowChartName(dir, multipleCharts) {
		logCtx, flush := clilog.WithSectionContext(ctx, dir)
		defer func() { _ = flush() }() // Ignore errors. If logging fails, there's nowhere else to report it
		ctx = logCtx
	}

	if err := GenerateJsonSchema(ctx, config); err != nil {
		logger := clilog.FromContext(ctx)
		logger.ErrorContext(ctx, "", "error", err)
		return false
	}
	return true
}

func shouldShowChartName(dir string, multipleCharts bool) bool {
	return multipleCharts || dir != "."
}

// Generate JSON schema
func GenerateJsonSchema(ctx context.Context, config *Config) error {
	start := time.Now()
	mergedSchema, err := buildJSONSchema(ctx, config)
	if err != nil {
		return err
	}

	indentString := strings.Repeat(" ", config.Indent)
	before, after, err := WriteOutput(mergedSchema, filepath.FromSlash(config.Output), indentString)
	if err != nil {
		return err
	}

	logger := clilog.FromContext(ctx)
	logger.InfoContext(ctx, styledOutput(config.Output),
		"size", clilog.Styled(formatSizeBytes(after), clilog.Muted),
		"diff", styledSizeDiff(before, after),
		"took", time.Since(start),
	)
	return nil
}

func styledOutput(output string) string {
	if output == "-" {
		return "<stdout>"
	}
	return filepath.Base(output)
}

func styledSizeDiff(before, after int) any {
	diff := after - before
	switch {
	case before == 0:
		return clilog.Styled("new", clilog.DiffAdd)
	case diff == 0:
		return clilog.Styled("unchanged", clilog.Muted)
	case diff > 0:
		return clilog.Styled("+"+formatSizeBytes(diff), clilog.DiffAdd)
	default:
		return clilog.Styled(formatSizeBytes(diff), clilog.DiffRemove)
	}
}

// buildJSONSchema parses and validates the configured input files and returns
// the merged, JSON-Schema-compliant schema, without writing any output. It is
// shared by [GenerateJsonSchema] and "helm schema lint" so both run the exact
// same parsing and validation.
func buildJSONSchema(ctx context.Context, config *Config) (*Schema, error) {
	// Check if the values flag is set
	if len(config.Values) == 0 {
		return nil, errors.New("values flag is required")
	}
	if countOccurrencesSlice(config.Values, "-") > 1 {
		return nil, errors.New("values flag must not contain multiple stdin (\"-f -\")")
	}

	// Validate the indentation
	if config.Indent <= 0 {
		return nil, errors.New("indentation must be a positive number")
	}
	if config.Indent%2 != 0 {
		return nil, errors.New("indentation must be an even number")
	}

	// Initialize a Schema to hold the merged YAML data
	mergedSchema := &Schema{}

	// Iterate over the input YAML files
	for _, filePath := range config.Values {
		fileReferrer, content, err := readInputFile(os.Stdin, filePath, config.BaseDir)
		if err != nil {
			return nil, fmt.Errorf("read --values=%q: %w", filePath, err)
		}

		// Change Window's CRLF to LF line endings
		// as the YAML parser incorrectly includes them in comments otherwise
		content = bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n"))

		var node yaml.Node
		if err := yaml.Unmarshal(content, &node); err != nil {
			return nil, errors.New("error unmarshalling YAML")
		}

		if len(node.Content) == 0 {
			continue // Skip empty files
		}

		rootNode := node.Content[0]
		properties := new(omap.Map[string, *Schema])
		required := []string{}

		for i := 0; i < len(rootNode.Content); i += 2 {
			keyNode := rootNode.Content[i]
			valNode := rootNode.Content[i+1]
			schema, err := parseNode(Ptr{keyNode.Value}, keyNode, valNode, config.UseHelmDocs)
			if err != nil {
				return nil, fmt.Errorf("parse schema: %w", err)
			}

			// Exclude hidden nodes
			if schema != nil && !schema.Hidden {
				properties.Set(keyNode.Value, schema)
				if schema.RequiredByParent {
					required = append(required, keyNode.Value)
				}
			}
		}

		// Create a temporary Schema to merge from the nodes
		tempSchema := &Schema{
			Type:        TypeObject,
			Properties:  properties,
			Required:    required,
			Title:       config.SchemaRoot.Title,
			Description: config.SchemaRoot.Description,
			ID:          config.SchemaRoot.ID,
		}

		tempSchema.SetReferrer(fileReferrer)
		// Set root $ref after updating the referrer on all other $refs
		if config.SchemaRoot.Ref != "" {
			tempSchema.Ref = config.SchemaRoot.Ref
			tempSchema.RefReferrer = config.SchemaRoot.RefReferrer
		}

		// Apply "$ref: $k8s/..." transformation
		if err := updateRefK8sAlias(tempSchema, config.K8sSchemaURL, config.K8sSchemaVersion); err != nil {
			return nil, fmt.Errorf("%s: %w", filePath, err)
		}

		// Merge with existing data
		mergedSchema = mergeSchemas(mergedSchema, tempSchema)
		mergedSchema.Required = uniqueStringAppend(mergedSchema.Required, required)
	}

	return applyPostProcessing(ctx, config, mergedSchema)
}

func applyPostProcessing(ctx context.Context, config *Config, schema *Schema) (*Schema, error) {
	if config.Bundle {
		cacheMinDuration, err := ParseCacheMinDuration(config.BundleCacheMin)
		if err != nil {
			return nil, err
		}
		httpCache := NewDefaultHTTPCache(cacheMinDuration)
		if err := Bundle(ctx, schema, config.Output, config.BundleRoot, config.BundleWithoutID, config.K8sSchemaURL, config.K8sSchemaVersion, httpCache); err != nil {
			return nil, err
		}
	}

	if config.SchemaRoot.AdditionalProperties != nil {
		schema.AdditionalProperties = SchemaBool(*config.SchemaRoot.AdditionalProperties)
	} else if config.NoAdditionalProperties {
		// The root carries a $ref of its own when --schema-root.ref is used, so it needs
		// the same applicator-aware treatment as every node below it.
		setNoAdditionalProperties(schema, config.Draft)
	}

	applyNullable(schema, config.Nullable)

	// Ensure merged Schema is JSON Schema compliant
	if err := ensureCompliant(schema, config.NoAdditionalProperties, config.NoDefaultGlobal, config.Draft); err != nil {
		return nil, err
	}

	// Determine the schema URL based on the draft version
	schemaURL, err := getSchemaURL(config.Draft)
	if err != nil {
		return nil, err
	}
	schema.Schema = schemaURL // Include the schema draft version
	schema.Type = TypeObject

	applyMarkdownDescription(schema, config.MarkdownDescription)
	return schema, nil
}

// readInputFile reads the values file, or stdin if the path is "-".
// The baseDir is used as referrer for stdin, which defaults to the current working directory.
func readInputFile(stdin io.Reader, filePath, baseDir string) (Referrer, []byte, error) {
	if filePath == "-" {
		content, err := io.ReadAll(stdin)
		if err != nil {
			return Referrer{}, nil, fmt.Errorf("error reading from stdin: %w", err)
		}

		dir, err := filepath.Abs(cmp.Or(baseDir, "."))
		if err != nil {
			return Referrer{}, nil, fmt.Errorf("get directory as referrer for stdin: %w", err)
		}

		return ReferrerDir(dir), content, nil
	}

	filePathAbs, err := filepath.Abs(filepath.FromSlash(filePath))
	if err != nil {
		return Referrer{}, nil, fmt.Errorf("get absolute path: %w", err)
	}

	content, err := os.ReadFile(filepath.Clean(filePath))
	if err != nil {
		return Referrer{}, nil, fmt.Errorf("error reading YAML file(s): %w", err)
	}

	return ReferrerDir(filepath.Dir(filePathAbs)), content, nil
}

func WriteOutput(mergedSchema *Schema, outputPath, indent string) (before, after int, err error) {
	// If validation is successful, marshal the schema and save to the file
	jsonBytes, err := json.Marshal(mergedSchema,
		jsontext.WithIndent(indent),
		json.Deterministic(true))
	if err != nil {
		return 0, 0, err
	}
	jsonBytes = append(jsonBytes, '\n')

	// Write the JSON schema to the output file
	before, after, err = writeOutputFile(os.Stdout, outputPath, jsonBytes)
	if err != nil {
		return 0, 0, fmt.Errorf("write output schema: %w", err)
	}

	return before, after, nil
}

//gosec:disable G304 -- path is provided by the user, but that's intentional.
func writeOutputFile(stdout io.Writer, path string, content []byte) (before, after int, err error) {
	if path == "-" {
		if _, err = stdout.Write(content); err != nil {
			return 0, 0, fmt.Errorf("write schema to stdout: %w", err)
		}
		return 0, len(content), nil
	}

	// Don't touch the file if its content is already up to date, so that
	// modification times stay stable for tooling that watches the file.
	existing, err := os.ReadFile(path)
	if err == nil && bytes.Equal(existing, content) {
		return len(existing), len(content), nil
	}

	if err := os.WriteFile(path, content, 0o600); err != nil {
		return 0, 0, fmt.Errorf("write output schema: %w", err)
	}
	return len(existing), len(content), nil
}

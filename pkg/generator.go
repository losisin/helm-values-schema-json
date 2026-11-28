package pkg

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Generate JSON schema for multiple chart directories
func GenerateForCharts(ctx context.Context, dirs []string, cb *ConfigBuilder) error {
	previousWorkingDir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get current working directory: %w", err)
	}
	for _, dir := range dirs {
		cb := cb.Clone()
		if err := cb.LoadFile(filepath.Join(dir, ".schema.yaml"), false); err != nil {
			// User might've supplied '--config=other-config.yaml'
			// and that config is still used for the base config values,
			// but when doing '--recursive' then we require the file name to be '.schema.yaml'
			// for the per-chart settings.
			return fmt.Errorf("load \".schema.yaml\" config in chart %q: %w", dir, err)
		}
		nestedConfig, err := cb.Build()
		if err != nil {
			return fmt.Errorf("load .schema.yaml config in chart %q: %w", dir, err)
		}
		if err := os.Chdir(dir); err != nil {
			return fmt.Errorf("chdir into chart %q: %w", dir, err)
		}
		if err := GenerateJsonSchema(ctx, nestedConfig); err != nil {
			return fmt.Errorf("generate schema for %q: %w", dir, err)
		}
		if err := os.Chdir(previousWorkingDir); err != nil {
			return fmt.Errorf("chdir back to previous working directory: %w", err)
		}
	}
	return nil
}

// Generate JSON schema
func GenerateJsonSchema(ctx context.Context, config *Config) error {
	mergedSchema, err := buildJSONSchema(ctx, config)
	if err != nil {
		return err
	}

	indentString := strings.Repeat(" ", config.Indent)
	return WriteOutput(ctx, mergedSchema, filepath.FromSlash(config.Output), indentString)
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

	// Determine the schema URL based on the draft version
	schemaURL, err := getSchemaURL(config.Draft)
	if err != nil {
		return nil, err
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
		fileReferrer, content, err := readInputFile(os.Stdin, filePath)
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
		properties := make(map[string]*Schema)
		required := []string{}

		for i := 0; i < len(rootNode.Content); i += 2 {
			keyNode := rootNode.Content[i]
			valNode := rootNode.Content[i+1]
			schema, err := parseNode(NewPtr(keyNode.Value), keyNode, valNode, config.UseHelmDocs)
			if err != nil {
				return nil, fmt.Errorf("parse schema: %w", err)
			}

			// Exclude hidden nodes
			if schema != nil && !schema.Hidden {
				properties[keyNode.Value] = schema
				if schema.RequiredByParent {
					required = append(required, keyNode.Value)
				}
			}
		}

		// Create a temporary Schema to merge from the nodes
		tempSchema := &Schema{
			Type:        "object",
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

	if config.Bundle {
		cacheMinDuration, err := ParseCacheMinDuration(config.BundleCacheMin)
		if err != nil {
			return nil, err
		}
		if err := Bundle(ctx, mergedSchema, config.Output, config.BundleRoot, config.BundleWithoutID, config.K8sSchemaURL, config.K8sSchemaVersion, cacheMinDuration); err != nil {
			return nil, err
		}
	}

	if config.SchemaRoot.AdditionalProperties != nil {
		mergedSchema.AdditionalProperties = SchemaBool(*config.SchemaRoot.AdditionalProperties)
	} else if config.NoAdditionalProperties {
		// The root carries a $ref of its own when --schema-root.ref is used, so it needs
		// the same applicator-aware treatment as every node below it.
		setNoAdditionalProperties(mergedSchema, config.Draft)
	}

	// Ensure merged Schema is JSON Schema compliant
	if err := ensureCompliant(mergedSchema, config.NoAdditionalProperties, config.NoDefaultGlobal, config.Draft); err != nil {
		return nil, err
	}
	mergedSchema.Schema = schemaURL // Include the schema draft version
	mergedSchema.Type = "object"

	return mergedSchema, nil
}

func readInputFile(stdin io.Reader, filePath string) (Referrer, []byte, error) {
	if filePath == "-" {
		content, err := io.ReadAll(stdin)
		if err != nil {
			return Referrer{}, nil, fmt.Errorf("error reading from stdin: %w", err)
		}

		cwd, err := os.Getwd()
		if err != nil {
			return Referrer{}, nil, fmt.Errorf("get directory as referrer for stdin: %w", err)
		}

		return ReferrerDir(cwd), content, nil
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

func WriteOutput(ctx context.Context, mergedSchema *Schema, outputPath, indent string) error {
	logger := LoggerFromContext(ctx)

	// If validation is successful, marshal the schema and save to the file
	jsonBytes, err := json.MarshalIndent(mergedSchema, "", indent)
	if err != nil {
		return err
	}
	jsonBytes = append(jsonBytes, '\n')

	// Write the JSON schema to the output file
	if err := writeOutputFile(os.Stdout, outputPath, jsonBytes); err != nil {
		return fmt.Errorf("write output schema: %w", err)
	}

	logger.Log("JSON schema successfully generated")
	return nil
}

//gosec:disable G304 -- path is provided by the user, but that's intentional.
func writeOutputFile(stdout io.Writer, path string, content []byte) error {
	if path == "-" {
		if _, err := stdout.Write(content); err != nil {
			return fmt.Errorf("write schema to stdout: %w", err)
		}
		return nil
	}

	// Don't touch the file if its content is already up to date, so that
	// modification times stay stable for tooling that watches the file.
	if existing, err := os.ReadFile(path); err == nil && bytes.Equal(existing, content) {
		return nil
	}

	if err := os.WriteFile(path, content, 0o600); err != nil {
		return fmt.Errorf("write output schema: %w", err)
	}
	return nil
}

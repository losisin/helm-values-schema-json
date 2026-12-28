# helm values schema json plugin

[![ci](https://github.com/losisin/helm-values-schema-json/actions/workflows/ci.yaml/badge.svg?branch=main)](https://github.com/losisin/helm-values-schema-json/actions/workflows/ci.yaml)
[![codecov](https://codecov.io/gh/losisin/helm-values-schema-json/graph/badge.svg?token=0QQVCFJH84)](https://codecov.io/gh/losisin/helm-values-schema-json)
[![Static Badge](https://img.shields.io/badge/licence%20-%20MIT-green)](https://github.com/losisin/helm-values-schema-json/blob/main/LICENSE)
[![GitHub release (with filter)](https://img.shields.io/github/v/release/losisin/helm-values-schema-json)](https://github.com/losisin/helm-values-schema-json/releases)
![GitHub Downloads (all assets, all releases)](https://img.shields.io/github/downloads/losisin/helm-values-schema-json/total)

Helm plugin for generating `values.schema.json` from single or multiple values files. Schema can be enriched by reading annotations from comments. Works only with Helm3 charts.

## Installation

```bash
helm plugin install https://github.com/losisin/helm-values-schema-json.git
```

## Upgrading

```bash
helm plugin update schema
```

See changelogs:

- [Breaking changes](./docs/upgrading.md)
- [Full release notes in GitHub Releases](https://github.com/losisin/helm-values-schema-json/releases)

## Features

- Add multiple values files and merge them together - default is `values.yaml` in the current working directory
- Save output with custom name and location - default is `values.schema.json` in current working directory
- Generate schemas for multiple charts at once, or find all charts in a directory recursively
- Use preferred schema draft version - default is draft 2020
- Read annotations from comments.
- Read description from [helm-docs](https://github.com/norwoodj/helm-docs)
- Bundling subschemas referenced in `$ref`

See [docs](./docs/README.md) for more info or checkout example yaml files
in [testdata](./testdata).

## Integrations

There are several ways to automate schema generation with this plugin. Main reason is that the json schema file can be hard to follow and we as humans tend to forget and update routine tasks. So why not automate it?

### GitHub actions

There is GitHub action that I've build using typescript and published on marketplace. You can find it [here](https://github.com/marketplace/actions/helm-values-schema-json-action). Basic usage is as follows:

```yaml
name: Generate values schema json
on:
  - pull_request
jobs:
  generate:
    runs-on: ubuntu-latest
    steps:
    - uses: actions/checkout@v4
      with:
        ref: ${{ github.event.pull_request.head.ref }}
      - name: Generate values schema json
        uses: losisin/helm-values-schema-json-action@v1
        with:
          input: values.yaml
```

### pre-commit hook

With pre-commit, you can ensure your JSON schema is kept up-to-date each time you make a commit.

First [install pre-commit](https://pre-commit.com/#install) and then create or update a `.pre-commit-config.yaml` in the root of your Git repo with at least the following content:

```yaml
repos:
  - repo: https://github.com/losisin/helm-values-schema-json
    rev: v1.7.2
    hooks:
      - id: helm-schema
        args: ["--values", "values.yaml"]
```

Then run:

```bash
pre-commit install
pre-commit install-hooks
```

Further changes to your chart files will cause an update to json schema when you make a commit.

If you have multiple charts in your repository, then use `--recursive` to find them all:

```yaml
repos:
  - repo: https://github.com/losisin/helm-values-schema-json
    rev: v1.7.2
    hooks:
      - id: helm-schema
        args: ["--recursive", "./charts"]
```

### Husky

This is a great tool for adding git hooks to your project. You can find it's documentation [here](https://typicode.github.io/husky/). Here is how you can use it:

```json
"husky": {
  "hooks": {
    "pre-commit": "helm schema --values values.yaml"
  }
},
```

### CI/CD fail-on-diff

You can use this plugin in your CI/CD pipeline to ensure that the schema is always up-to-date. Here is an example for GitLab [#82](https://github.com/losisin/helm-values-schema-json/issues/82):

```yaml
schema-check:
  script:
    - cd path/to/helm/chart
    - helm schema -output generated-schema.json
    - CURRENT_SCHEMA=$(cat values.schema.json)
    - GENERATED_SCHEMA=$(cat generated-schema.json)
    - |
      if [ "$CURRENT_SCHEMA" != "$GENERATED_SCHEMA" ]; then
        echo "Schema must be re-generated! Run 'helm schema' in the helm-chart directory" 1>&2
        exit 1
      fi
```

## Usage

```console
$ helm schema --help
Usage:
  helm schema [directory] [flags]

Flags:
      --bundle[=true|false]                              Bundle referenced ($ref) subschemas into a single file inside $defs
      --bundle-cache-min string                          Minimum cache duration for downloaded schemas, e.g. 24h or 30m. Raises short server Cache-Control max-age values; empty follows the server
      --bundle-root string                               Root directory to allow local referenced files to be loaded from (default current working directory)
      --bundle-strip-schema enum                         Change removal of $schema in bundled subschemas.
                                                         - "auto" removes $schema when redundant or invalid.
                                                         - "keep" keeps all $schema intact.
                                                         - "drop" removes all $schema from subschemas.
                                                          (default auto)
      --bundle-without-id[=true|false]                   Bundle without using $id to reference bundled schemas, which improves compatibility with e.g the VS Code JSON extension
      --color enum                                       Show colored terminal output. One of: auto, always, never (default auto)      --config string                                    Config file for setting defaults.
                                                         When not set, each chart directory uses its own '.schema.yaml' file, if it exists.
                                                         When set, the same config file is used for all chart directories. (default ".schema.yaml")
      --draft int                                        Draft version (4, 6, 7, 2019, or 2020) (default 2020)
      --exclude strings                                  Directory names to skip when using '--recursive', e.g '--exclude=node_modules,vendor'.
                                                         Supports wildcards like 'tmp-*', which are matched against the directory name only.
  -h, --help[=true|false]                                help for helm schema
  -H, --hidden[=true|false]                              Include hidden directories (dirs that start with a dot, e.g '.my-hidden-dir/') when using '--recursive'.
                                                         Version control directories like '.git' are always skipped.
      --indent int                                       Indentation spaces (even number) (default 4)
      --k8s-schema-url string                            URL template used in $ref: $k8s/... alias (default "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/master/{{ .K8sSchemaVersion }}/")
      --k8s-schema-version string                        Version used in the --k8s-schema-url template for $ref: $k8s/... alias
      --markdown-description enum                        Change markdownDescription behavior.
                                                         - "keep" makes no changes, keeping explicit 'markdownDescription' intact.
                                                         - "copy" reuses 'description' as 'markdownDescription' when unset.
                                                         - "only" same as "copy", but also remove 'description'.
                                                         - "drop" remove all 'markdownDescription' from final schema.
                                                          (default keep)
      --no-additional-properties[=true|false]            Default additionalProperties to false for all objects in the schema, or unevaluatedProperties where properties also come from a $ref or allOf
      --no-default-global[=true|false]                   Disable automatic injection of 'global' property when schema root does not allow it
      --nullable enum                                    Change nullable behavior. Explicit '# @schema nullable: true/false' is always kept intact.
                                                         - "none" makes no changes, keeping explicit 'nullable' intact.
                                                         - "auto" apply nullable to keys that Helm deletes when set to null.
                                                         - "all" make all object properties nullable by default.
                                                          (default auto)
  -o, --output string                                    Output file path (default "values.schema.json")
  -q, --quiet[=true|false]                               Show less information in log output (error logs only)
  -r, --recursive[=true|false]                           Look for chart directories recursively inside the current or provided directories,
                                                         i.e directories that contain all of the '--recursive-markers' files.
      --recursive-markers strings                        Files that '--recursive' searches for when picking directories.
                                                         Set to empty (--recursive-markers="") to use all nested directories. (default [Chart.yaml])
      --schema-root.additional-properties[=true|false]   Allow additional properties
      --schema-root.description string                   JSON schema description
      --schema-root.id string                            JSON schema ID
      --schema-root.ref string                           JSON schema URI reference. Relative to current working directory when using "-bundle true".
      --schema-root.title string                         JSON schema title
      --use-helm-docs[=true|false]                       Read description from https://github.com/norwoodj/helm-docs comments
  -f, --values strings                                   One or more YAML files as inputs. Use comma-separated list or supply flag multiple times (default [values.yaml])
  -v, --verbose[=true|false]                             Show more information in log output (all logs, including debug logs)
      --version[=true|false]                             version for helm schema
```

### Lint subcommand

Use `helm schema lint` to validate your config file and its input values files
without generating a schema. It parses the input files using the same parsing as
schema generation and reports any errors, and warns about unknown fields in the
config file (`.schema.yaml`):

```console
$ helm schema lint
No issues found
```

Pass `--strict` to exit with a non-zero code when any warning is reported, which
is useful in CI:

```console
$ helm schema lint --strict
warning: line 4: field fooBar is not a known config field
Found 1 warning(s)
Error: found 1 warning(s) in strict mode
```

```console
$ helm schema lint --help
Usage:
  helm schema lint [flags]

Flags:
  -h, --help     help for lint
      --strict   Fail with a non-zero exit code when any warning is reported

Global Flags:
      --color enum             Show colored terminal output. One of: auto, always, never (default auto)
      --config string          Config file for setting defaults.
                               When not set, each chart directory uses its own '.schema.yaml' file, if it exists.
                               When set, the same config file is used for all chart directories. (default ".schema.yaml")
  -q, --quiet[=true|false]     Show less information in log output (error logs only)
  -v, --verbose[=true|false]   Show more information in log output (all logs, including debug logs)
```

### Bundle subcommand

Use `helm schema bundle` to run only the bundler on an existing JSON schema file
and print the bundled result to stdout, without generating a new schema from
values files:

```console
$ helm schema bundle values.schema.json
{
  ...
}
```

This resolves every `$ref` in the file, stores the referenced subschemas inside
`$defs`, and prints the bundled schema. It is the same bundling that
`helm schema --bundle` performs while generating a schema, but applied to an
already-existing schema file.

```console
$ helm schema bundle --help
Usage:
  helm schema bundle SCHEMA_FILE [flags]

Flags:
      --bundle-cache-min string     Minimum cache duration for downloaded schemas, e.g. 24h or 30m. Raises short server Cache-Control max-age values; empty follows the server
      --bundle-root string          Root directory to allow local referenced files to be loaded from (default current working directory)
      --bundle-strip-schema enum    Change removal of $schema in bundled subschemas.
                                    - "auto" removes $schema when redundant or invalid.
                                    - "keep" keeps all $schema intact.
                                    - "drop" removes all $schema from subschemas.
                                    (default auto)
      --bundle-without-id           Bundle without using $id to reference bundled schemas, which improves compatibility with e.g the VS Code JSON extension
  -h, --help                        help for bundle
      --indent int                  Indentation spaces (even number) (default 4)
      --k8s-schema-url string       URL template used in $ref: $k8s/... alias (default "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/master/{{ .K8sSchemaVersion }}/")
      --k8s-schema-version string   Version used in the --k8s-schema-url template for $ref: $k8s/... alias

Global Flags:
      --color enum             Show colored terminal output. One of: auto, always, never (default auto)
      --config string          Config file for setting defaults.
                               When not set, each chart directory uses its own '.schema.yaml' file, if it exists.
                               When set, the same config file is used for all chart directories. (default ".schema.yaml")
  -q, --quiet[=true|false]     Show less information in log output (error logs only)
  -v, --verbose[=true|false]   Show more information in log output (all logs, including debug logs)
```

> [!NOTE]
> The `bundle` command does **not** load settings from `.schema.yaml` (or `--config`).
> It applies only the flags shown above. Config-file fields such as `bundleRoot`,
> `indent`, and `k8sSchemaVersion` are ignored when bundling an existing schema file —
> pass the corresponding `--bundle-root`, `--indent`, and `--k8s-schema-version` flags
> directly instead. The `--config` flag is inherited from the root command but has no
> effect on `bundle`.

### Configuration file

Uses `.schema.yaml` in the chart directory, which is the current working directory
unless you [pass chart directories as arguments](#multiple-charts).
Example:

```yaml
# .schema.yaml
# yaml-language-server: $schema=https://github.com/losisin/helm-values-schema-json/raw/refs/heads/main/config.schema.json

values:
  - values.yaml

draft: 2020
indent: 4
output: values.schema.json

bundle: false
bundleRoot: ""
bundleWithoutID: false
bundleStripSchema: auto
bundleCacheMin: ""

k8sSchemaURL: https://raw.githubusercontent.com/yannh/kubernetes-json-schema/refs/heads/master/{{ .K8sSchemaVersion }}/
k8sSchemaVersion: "v1.33.1"

useHelmDocs: false

noAdditionalProperties: false
noDefaultGlobal: false

schemaRoot:
  id: https://example.com/schema
  title: Helm Values Schema
  description: Schema for Helm values
  additionalProperties: true
  # Allow top-level keys matching a pattern. Only available in the config file
  patternProperties:
    "^x-": {}
```

All options available from CLI can be set in this file, except for the flags used to
[find chart directories](#multiple-charts), such as `--recursive`.
However, do note that the file uses camelCase, while the flags uses kebab-case.

Then, just run the plugin without any arguments:

```bash
helm schema
```

You can override which config file to use with the `--config` flag:

```bash
helm schema --config ./my-helm-schema-config.yaml
```

Options are taken from (in order of precedence):

1. Flags set on the command line
2. The config file: either `--config`, or the `.schema.yaml` in the chart directory
3. Default values

Multiple `.schema.yaml` files are never merged.

### Multiple charts

Supports targeting multiple chart directories:

```bash
helm schema ./charts/my-first-chart ./charts/my-second-chart
# outputs ./charts/my-first-chart/values.schema.json
# outputs ./charts/my-second-chart/values.schema.json
```

All relative paths, such as `--values`, `--output`, and `--bundle-root`,
are then relative to each chart directory. For example:

```bash
helm schema ./my-chart --values other-values.yaml
# reads ./my-chart/other-values.yaml
# outputs ./my-chart/values.schema.json
```

Each chart uses the `.schema.yaml` config file in its own chart directory, if it exists:

```bash
helm schema ./charts/my-first-chart ./charts/my-second-chart
# reads ./charts/my-first-chart/.schema.yaml
# reads ./charts/my-second-chart/.schema.yaml
```

To use the same config file for all charts, then set `--config`,
which is relative to the current working directory instead of the chart directory:

```bash
helm schema ./charts/my-first-chart ./charts/my-second-chart --config ./shared.schema.yaml
# reads ./shared.schema.yaml
# ignores ./charts/my-first-chart/.schema.yaml
# ignores ./charts/my-second-chart/.schema.yaml
```

Reading values from stdin (`--values -`) and writing the schema to stdout (`--output -`)
only work with a single chart, so they can't be used together with multiple charts or `--recursive`.

### Recursive

Use `--recursive`/`-r` to find all charts in directories:

```bash
helm schema --recursive
# looks for **/Chart.yaml
```

```bash
helm schema -r ./charts ../other-repo/charts
# looks for ./charts/**/Chart.yaml
# looks for ../other-repo/charts/**/Chart.yaml
```

Chart directories are the ones containing a `Chart.yaml` file.
Use `--recursive-markers=other-file.txt` to look for other files instead.

```bash
helm schema -r --recursive-markers=other-file.txt
# looks for **/other-file.txt
```

```bash
helm schema -r --recursive-markers=""
# looks for **/
```

Use `--exclude` to skip directories by name, e.g

```bash
helm schema -r --exclude node_modules --exclude "tmp-*"
```

Additionally:

- Hidden directories (starting with a dot, e.g `.github/`) are skipped,
  unless `--hidden` (or `-H`) is set.
- Version control directories, such as `.git/`, are always skipped.
- Directories passed as arguments are always searched,
  even if they are hidden or matched by `--exclude`.
- Symlinked chart directories are found, but symlinks are not searched inside of.

### CLI

#### Basic

In most cases you will want to run the plugin with default options:

```bash
$ helm schema
```

This will read `values.yaml`, set draft version to `2020-12` and save output to `values.schema.json`.

#### Extended

##### Multiple values files

Merge multiple values files, set json-schema draft version explicitly and save output to `my.schema.json`:

`values_1.yaml`

```yaml
nodeSelector:
  kubernetes.io/hostname: ""
dummyList:
  - "a"
  - "b"
  - "c"
key1: "asd"
key2: 42
key3: {}
key4: []
```

`custom/path/values_2.yaml`

```yaml
nodeSelector:
  kubernetes.io/hostname: "node1"
deep:
  deep1:
    deep2:
      deep3:
        deep4: "asdf"
```

Run the following command to merge the yaml files and output json schema:

```bash
helm schema --values values_1.yaml,custom/path/values_2.yaml --draft 7 --output my.schema.json
```

Output will be something like this:

```json
{
  "$schema": "http://json-schema.org/draft-07/schema#",
  "type": "object",
  "properties": {
    "deep": {
      "type": "object",
      "properties": {
        "deep1": {
          "type": "object",
          "properties": {
            "deep2": {
              "type": "object",
              "properties": {
                "deep3": {
                  "type": "object",
                  "properties": {
                    "deep4": {
                      "type": "string"
                    }
                  }
                }
              }
            }
          }
        }
      }
    },
    "dummyList": {
      "type": "array",
      "items": {
        "type": "string"
      }
    },
    "key1": {
      "type": "string"
    },
    "key2": {
      "type": "integer"
    },
    "key3": {
      "type": "object"
    },
    "key4": {
      "type": "array"
    },
    "nodeSelector": {
      "type": "object",
      "properties": {
        "kubernetes.io/hostname": {
          "type": "string"
        }
      }
    }
  }
}
```

> [!NOTE]
> When using multiple values files as input, the plugin follows Helm's behavior.
> This means that if the same yaml keys are present in multiple files,
> the latter file will take precedence over the former.
> The same applies to annotations in comments.
> Therefore, the order of the input files is important.
>
> However, there are some exceptions:
>
> - inferred types are combined instead of overridden, see docs on [Multiple types](docs/README.md#multiple-types)
> - for `hidden`, `skipProperties`, and `mergeProperties` annotations, see docs on [hidden](docs/README.md#hidden)
> - for `infer`, see docs on [infer](docs/README.md#infer)
>
> The same goes for items in a list, as they all share one schema:
> annotations on a later item take precedence over those on earlier items.

##### Root JSON object properties

Adding ID, title and description to the schema:

`basic.yaml`

```yaml
image:
  repository: nginx
  tag: latest
  pullPolicy: Always
```

```bash
helm schema --values values.yaml --schema-root.id "https://example.com/schema" --schema-root.ref "schema/product.json" -schema-root.title "My schema" --schema-root.description "This is my schema"
```

Generated schema will be:

```json
{
  "$id": "https://example.com/schema",
  "$ref": "schema/product.json",
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "additionalProperties": true,
  "description": "This is my schema",
  "properties": {
    "image": {
      "properties": {
        "pullPolicy": {
          "type": "string"
        },
        "repository": {
          "type": "string"
        },
        "tag": {
          "type": "string"
        }
      },
      "type": "object"
    }
  },
  "title": "My schema",
  "type": "object"
}
```

## Issues, Features, Feedback

Your input matters. Feel free to open [issues](https://github.com/losisin/helm-values-schema-json/issues) for bugs, feature requests, or any feedback you may have. Check if a similar issue exists before creating a new one, and please use clear titles and explanations to help understand your point better. Your thoughts help me improve this project!

### How to Contribute

🌟 Thank you for considering contributing to my project! Your efforts are incredibly valuable. To get started:

1. Fork the repository.
2. Create your feature branch: `git checkout -b feature/YourFeature`
3. Commit your changes: `git commit -am 'Add: YourFeature'`
4. Push to the branch: `git push origin feature/YourFeature`
5. Submit a pull request! 🚀

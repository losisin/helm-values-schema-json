# Annotations from comments

JSON schema is partially implemented in this tool.

It supports both comments directly above, directly below,
and on the same line to add annotations for the schema.
The comment must start with `# @schema`, which is used to avoid interference
with tools like [helm-docs](https://github.com/norwoodj/helm-docs).

Multiple annotations can be added to a single line separated by semicolon.

Example:

```yaml
# On the same line
fullnameOverride: "myapp" # @schema maxLength:10;pattern:^[a-z]+$

# On the line above
# @schema maxLength:10;pattern:^[a-z]+$
nameOverride: "myapp"

# On the line below (double-check that indentation matches)
resources:
  limits: {}
  requests: {}
# @schema additionalProperties:false
```

This will generate following schema:

```json
"fullnameOverride": {
  "type": "string",
  "pattern": "^[a-z]+$",
  "maxLength": 10
},
"nameOverride": {
  "type": "string",
  "pattern": "^[a-z]+$",
  "maxLength": 10
},
"resources": {
  "type": "object",
  "properties": {
    "limits": {
      "type": "object"
    },
    "requests": {
      "type": "object"
    }
  },
  "additionalProperties": false
}
```

> aside: Support for comments above and below the property was introduced
> in v2.0.0. If you're using a version before v2.0.0 then only comments at the
> end of the same line is supported.

The following annotations are supported:

- [Validation Keywords for Any Instance Type](#validation-keywords-for-any-instance-type)
  - [Type](#type)
  - [Multiple types](#multiple-types)
  - [Nullable](#nullable)
  - [Enum](#enum)
  - [ItemEnum](#itemEnum)
  - [Const](#const)
- [Strings](#strings)
  - [format](#format)
  - [maxLength](#maxlength)
  - [minLength](#minlength)
  - [pattern](#pattern)
- [Numbers](#numbers)
  - [multipleOf](#multipleof)
  - [maximum](#maximum)
  - [minimum](#minimum)
- [Arrays](#arrays)
  - [item](#item)
  - [itemFormat](#itemformat)
  - [itemPattern](#itempattern)
  - [itemRequired](#itemrequired)
  - [itemAdditionalProperties](#itemadditionalproperties)
  - [maxItems](#maxitems)
  - [minItems](#minitems)
  - [uniqueItems](#uniqueitems)
- [Objects](#objects)
  - [minProperties](#minproperties)
  - [maxProperties](#maxproperties)
  - [required](#required)
  - [patternProperties](#patternproperties)
  - [additionalProperties](#additionalproperties)
  - [mergeProperties](#mergeproperties)
- [Unevaluated Locations](#unevaluated-locations)
  - [unevaluatedProperties](#unevaluatedproperties)
- [Schema Inference](#schema-inference)
  - [infer](#infer)
- [Hidden Instances](#hidden-instances)
  - [hidden](#hidden)
- [Base URI, Anchors, and Dereferencing](#base-uri-anchors-and-dereferencing)
  - [$id](#id)
  - [$ref](#ref)
  - [itemRef](#itemRef)
  - [$k8s alias](#k8s-alias)
  - [bundling](#bundling)
- [Meta-Data Annotations](#meta-data-annotations)
  - [title and description](#title-and-description)
  - [markdownDescription](#markdowndescription)
  - [helm-docs](#helm-docs)
  - [examples](#examples)
  - [default](#default)
  - [readOnly](#readonly)
  - [deprecated and deprecationMessage](#deprecated-and-deprecationmessage)
- [Schema Composition](#schema-composition)
  - [allOf](#allof)
  - [anyOf](#anyof)
  - [oneOf](#oneof)
  - [not](#not)

## Validation Keywords for Any Instance Type

### Type

The `type` keyword is used to restrict a value to a specific primitive type.
There are several possible values for `type`:

- `string`
- `number`
- `integer`
- `boolean`
- `object`
- `array`
- `null`

### Multiple types

Default behaviour returns always a string unless annotation is used.
In that case, it returns array of strings.
Useful for keys without any value declared for documentation purposes. [section 6.1.1](https://json-schema.org/draft/2020-12/json-schema-validation#section-6.1.1)

```yaml
# -- (int) replica count
replicaCount: # @schema type:[integer, null]
```

```json
"replicaCount": {
  "type": [
    "integer",
    "null"
  ]
}
```

When a key has values of different types, such as in the items of a list,
the inferred type combines all of them.
Any `# @schema type: ...` annotation does override this "inferring behavior".

```yaml
myNumList: [1, 2.5] # "integer + number" combines into just "number"
myMixedList: [auto, false, null]
myOverrideList:
  - foo # @schema type: [string, integer, boolean]
  - 123
```

```json
"myNumList": {
  "type": ["array", "null"],
  "items": {
    "type": "number"
  }
},
"myMixedList": {
  "type": ["array", "null"],
  "items": {
    "type": ["boolean", "string", "null"]
  }
},
"myOverrideList": {
  "type": ["array", "null"],
  "items": {
    "type": ["boolean", "integer", "string"]
  }
}
```

Unquoted `y`, `n`, `yes`, `no`, `on`, and `off` (also capitalized, such as `Yes`
or `OFF`) are booleans, as Helm reads them. Quote them to get a string.

YAML anchors and aliases are resolved,
where an alias gets the type of the value it refers to.

```yaml
app:
  settings:
    writeNamespace: &writeNamespace app1
    watchNamespaces:
      - *writeNamespace
```

```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "type": "object",
  "properties": {
    "app": {
      "type": ["object", "null"],
      "properties": {
        "settings": {
          "type": ["object", "null"],
          "properties": {
            "writeNamespace": {
              "type": ["string", "null"]
            },
            "watchNamespaces": {
              "type": ["array", "null"],
              "items": {
                "type": "string"
              }
            }
          }
        }
      }
    }
  }
}
```

### Nullable

By default, properties that have a non-null value in your values files are made `nullable`,
to match Helm's coalescing feature: <https://github.com/helm/helm/blob/v4.3.2/pkg/chart/common/util/coalesce.go>
When a key with a non-null default is set to `null`, Helm deletes it before validating the values.

The `nullable` annotation is a shorthand that adds or removes `null` from the value's type.
It is semantically identical to listing or omitting `null` in [Multiple types](#multiple-types):

```yaml
# These are equivalent:
replicaCount1: # @schema type: [integer, null]
replicaCount2: # @schema type: integer; nullable
replicaCount3: 3 # @schema nullable
```

```json
"replicaCount1": {
  "type": [
    "integer",
    "null"
  ]
},
"replicaCount2": {
  "type": [
    "integer",
    "null"
  ]
},
"replicaCount3": {
  "type": [
    "integer",
    "null"
  ]
}
```

When nullable is turned on globally, you can opt out by setting `nullable: false`:

```yaml
replicaCount: 3 # @schema nullable: false
```

```json
"replicaCount": {
  "type": "integer"
}
```

You can control the default behavior with the `--nullable` flag or `nullable` config.
The flag/config value must be one of:

- `auto`: add in `null` to object properties that have a non-null value in the values files,
  except where you specify `nullable: false` (default).
  Helm keeps `null` on other keys and validates it against the schema.
  The rules may change in future versions to better follow Helm's behavior.
- `all`: add in `null` to all object properties, except where you specify `nullable: false`.
  This also includes properties without a value, such as inside bundled schemas.
- `none`: only keep `null` in the type when set explicitly.

As Helm only deletes object keys set to `null`, the `auto` and `all` settings only apply to
`properties`, `patternProperties`, `additionalProperties`, and `unevaluatedProperties`.
It does not apply to:

- `items` or `additionalItems`, as Helm keeps `null` values inside arrays
- properties that are `required`
- properties with `const`
- schemas inside `not`, `if`, `contains`, `propertyNames`, `dependentSchemas`,
  or `contentSchema`, as `null` would change their meaning.
- non-bundled referenced schemas, as they are not part of the generated schema
  When using [bundling](#bundling) with the `all` setting, the properties inside
  the bundled schemas are made nullable too, following the same rules.

In special cases, such as when using `$ref`, `allOf`, `if`/`then`/`else`, etc,
then we wrap it in `anyOf: [{type: null}, {...}]` to preserve the nullability:

```yaml
resources: {} # @schema $ref: $k8s/_definitions.json#/definitions/io.k8s.api.core.v1.ResourceRequirements
```

```json
"resources": {
  "anyOf": [
    {
      "type": "null"
    },
    {
      "$ref": "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/master/v1.33.1/_definitions.json#/definitions/io.k8s.api.core.v1.ResourceRequirements"
    }
  ]
}
```

### Enum

Array of JSON values. [section 6.1.2](https://json-schema.org/draft/2020-12/json-schema-validation#section-6.1.2)

```yaml
service: ClusterIP # @schema enum:[ClusterIP, LoadBalancer, null]
```

```json
"service": {
  "enum": [
    "ClusterIP",
    "LoadBalancer",
    null
  ],
  "type": "string"
}
```

### ItemEnum

This is a special annotation that applies [enum](#enum) on items of an array.

```yaml
port: [80, 443] # @schema itemEnum:[80, 8080, 443, 8443]
```

```json
"port": {
  "items": {
    "type": "number",
    "enum": [
      80,
      443,
      8080,
      8443
    ]
  },
  "type": [
    "array"
  ]
}
```

### Const

The `const` keyword is used to restrict instances to a single specific JSON value of any type including `null`. Therefore, `type` is redundant and dropped from generated schema. [section 6.1.3](https://json-schema.org/draft/2020-12/json-schema-validation#section-6.1.3)

```yaml
nameOverride: foo # @schema const: foo
```

```json
"nameOverride": {
  "const": "foo"
}
```

Omitting the value (`# @schema const`) reuses the field's own YAML value, so the example above is equivalent to:

```yaml
nameOverride: foo # @schema const
```

The same rules as [`default`](#default) apply: `# @schema const:` with a colon
and no value stays an error, maps and lists are reused whole, `hidden` still
removes what it removes, and `skipProperties` affects the generated schema
only.

## Strings

### format

String naming the format of the value. The specification defines [a set of formats](https://json-schema.org/draft/2020-12/json-schema-validation#section-7.3) (`date-time`, `email`, `hostname`, `uri`, `uuid`, …), and custom formats are allowed too.

With draft 2019-09 and 2020-12, `format` is an annotation by default: validators that don't assert formats, Helm included, accept any string. With draft 7 and earlier, validators check known formats, and Helm rejects values that don't match.

```yaml
contactEmail: "admin@example.com" # @schema format:email
```

This will generate the following schema:

```json
"contactEmail": {
  "format": "email",
  "type": "string"
}
```

### maxLength

Non-negative integer. [section 6.3.1](https://json-schema.org/draft/2020-12/json-schema-validation#section-6.3.1)

```yaml
nameOverride: "myapp" # @schema maxLength:10
```

This will generate following schema:

```json
"nameOverride": {
  "maxLength": 10,
  "type": "string"
}
```

### minLength

Non-negative integer. [section 6.3.1](https://json-schema.org/draft/2020-12/json-schema-validation#section-6.3.2)

```yaml
nameOverride: "myapp" # @schema minLength:3
```

This will generate following schema:

```json
"nameOverride": {
  "minLength": 3,
  "type": "string"
}
```

### pattern

String that is valid regular expression, according to the ECMA-262 regular expression dialect. [section 6.3.3](https://json-schema.org/draft/2020-12/json-schema-validation#section-6.3.3)

```yaml
nameOverride: "myapp" # @schema pattern:^[a-z]+$
```

This will generate following schema:

```json
"nameOverride": {
  "type": "string"
}
```

## Numbers

### multipleOf

Number greater than `0`. [section 6.2.1](https://json-schema.org/draft/2020-12/json-schema-validation#section-6.2.1)

```yaml
replicas: 2 # @schema multipleOf:2
```

```json
"replicas": {
  "multipleOf": 2,
  "type": "integer"
}
```

### maximum

Number. [section 6.2.2](https://json-schema.org/draft/2020-12/json-schema-validation#section-6.2.2)

```yaml
replicas: 2 # @schema maximum:10
```

```json
"replicas": {
  "maximum": 10,
  "type": "integer"
}
```

### minimum

Number. [section 6.2.4](https://json-schema.org/draft/2020-12/json-schema-validation#section-6.2.4)

```yaml
replicas: 5 # @schema minimum:2
```

```json
"replicas": {
  "minimum": 2,
  "type": "integer"
}
```

## Arrays

### item

This is a special annotation that sets the item type of arrays.

```yaml
imagePullSecrets: [] # @schema item: object
```

This will generate following schema:

```json
"imagePullSecrets": {
  "items": {
    "type": "object"
  }
}
```

### itemFormat

This is a special annotation that applies [format](#format) to string items of an array.

```yaml
hostnames: [] # @schema item:string; itemFormat:hostname
```

This will generate the following schema:

```json
"hostnames": {
  "items": {
    "format": "hostname",
    "type": "string"
  }
}
```

### itemPattern

This is a special annotation that applies [pattern](#pattern) to string items of an array.

```yaml
hostnames: [] # @schema item:string; itemPattern:^[a-z0-9.-]+$
```

This will generate the following schema:

```json
"hostnames": {
  "items": {
    "pattern": "^[a-z0-9.-]+$",
    "type": "string"
  }
}
```

### itemRequired

This is a special annotation that sets required properties on items of an array.

```yaml
env: [] # @schema item:object; itemRequired:[name, value]
```

This will generate following schema:

```json
"env": {
  "items": {
    "required": [
      "name",
      "value"
    ],
    "type": "object"
  }
}
```

### itemAdditionalProperties

This is a special annotation that sets `additionalProperties` on object items
of an array. It accepts a boolean or a schema object.

```yaml
env: [] # @schema item:object; itemAdditionalProperties:false
```

```json
"env": {
  "items": {
    "additionalProperties": false,
    "type": "object"
  }
}
```

### maxItems

Non-negative integer. [section 6.4.1](https://json-schema.org/draft/2020-12/json-schema-validation#section-6.4.1)

```yaml
dummyList: # @schema maxItems:5
  - "item1"
  - "item2"
  - "item3"
```

```json
"dummyList": {
  "items": {
    "type": "string"
  },
  "maxItems": 5,
  "type": "array"
}
```

### minItems

Non-negative integer. [section 6.4.2](https://json-schema.org/draft/2020-12/json-schema-validation#section-6.4.2)

```yaml
dummyList: # @schema minItems:2
  - "item1"
  - "item2"
  - "item3"
```

```json
"dummyList": {
  "items": {
    "type": "string"
  },
  "minItems": 2,
  "type": "array"
}
```

### uniqueItems

Boolean. [section 6.4.3](https://json-schema.org/draft/2020-12/json-schema-validation#section-6.4.3)

The `:true` part of `uniqueItems:true` is optional.

```yaml
dummyList: # @schema uniqueItems:true
  - "item1"
  - "item2"
  - "item3"

otherList: # @schema uniqueItems
  - "item1"
  - "item2"
  - "item3"
```

```json
"dummyList": {
  "items": {
    "type": "string"
  },
  "type": "array",
  "uniqueItems": true
},
"otherList": {
  "items": {
    "type": "string"
  },
  "type": "array",
  "uniqueItems": true
}
```

## Objects

### maxProperties

Non-negative integer. [section 6.5.1](https://json-schema.org/draft/2020-12/json-schema-validation#section-6.5.1)

```yaml
nodeSelector: # @schema maxProperties:10
  kubernetes.io/hostname: "my-node"
```

```json
"nodeSelector": {
  "maxProperties": 10,
  "properties": {
    "kubernetes.io/hostname": {
      "type": "string"
    }
  },
  "type": "object"
}
```

### minProperties

Non-negative integer. [section 6.5.2](https://json-schema.org/draft/2020-12/json-schema-validation#section-6.5.2)

```yaml
nodeSelector: # @schema minProperties:1
  kubernetes.io/hostname: "my-node"
```

```json
"nodeSelector": {
  "minProperties": 1,
  "properties": {
    "kubernetes.io/hostname": {
      "type": "string"
    }
  },
  "type": "object"
}
```

### required

This is a special annotation that adds the field's map key to its parent node's
`required` setting.

JSON Schema `required` is an array of unique strings. [section 6.5.3](https://json-schema.org/draft/2020-12/json-schema-validation#section-6.5.3)

The `:true` part of `required:true` is optional.

```yaml
image:
  repository: "nginx" # @schema required:true
  tag: "latest" # @schema required
  imagePullPolicy: "IfNotPresent"
```

```json
"image": {
  "properties": {
    "imagePullPolicy": {
      "type": "string"
    },
    "repository": {
      "type": "string"
    },
    "tag": {
      "type": "string"
    }
  },
  "required": [
    "repository",
    "tag"
  ],
  "type": "object"
}
```

### patternProperties

YAML object added "AS IS" to the node. [section 10.3.2.2](https://datatracker.ietf.org/doc/html/draft-bhutton-json-schema-00#section-10.3.2.2)

```yaml
image: # @schema patternProperties: {"^[a-z]$": {type: string}}
  repository: "nginx"
```

```json
"image": {
  "patternProperties": {
    "^[a-z]$": {
      "type": "string"
    }
  },
  "properties": {
    "repository": {
      "type": "string"
    }
  },
  "type": "object"
}
```

### additionalProperties

YAML object of a Schema or boolean. [section 10.3.2.3](https://datatracker.ietf.org/doc/html/draft-bhutton-json-schema-00#section-10.3.2.3)

```yaml
image: # @schema additionalProperties: false
  repository: "nginx"
```

```json
"image": {
  "additionalProperties": false,
  "properties": {
    "repository": {
      "type": "string"
    }
  },
  "type": "object"
}
```

```yaml
image: {} # @schema additionalProperties: {type: string}
```

```json
"image": {
  "additionalProperties": {
    "type": "string"
  },
  "type": "object"
}
```

### mergeProperties

(since v2.3.0)

This is a special annotation that merges all of the node's properties
into `additionalProperties`.

Useful when you have a YAML map where the map keys are arbitrary values,
such as when the map keys are resource names.

```yaml
services: # @schema mergeProperties: true
  my-frontend:
    image: example/webapp
    serviceType: LoadBalancer

  my-backend:
    image: example/backend
    ports:
      - 8080
```

```json
"services": {
  "type": "object",
  "additionalProperties": {
    "type": "object",
    "properties": {
      "image": {
        "type": "string"
      },
      "ports": {
        "type": "array",
        "items": {
          "type": "integer"
        }
      },
      "serviceType": {
        "type": "string"
      }
    }
  }
}
```

When using multiple values files, `mergeProperties` applies to that key in
all of the files, not only the file where the comment is written.

It must be on the first occurrence of the key,
as it can not be toggled after the first values were parsed.
Such a change is ignored with a warning.

The merged values are added to any `additionalProperties` annotation on the same key,
such as `# @schema mergeProperties; additionalProperties: {title: "Hello world"}`.

## Unevaluated Locations

### unevaluatedProperties

Boolean. [section 11.3](https://datatracker.ietf.org/doc/html/draft-bhutton-json-schema-00#section-11.3)

The `:true` part of `unevaluatedProperties:true` is optional.

```yaml
image: # @schema unevaluatedProperties: false
  repository: "nginx"

secrets: # @schema unevaluatedProperties
  foo: "bar"
```

```json
"image": {
  "unevaluatedProperties": false,
  "properties": {
    "repository": {
      "type": "string"
    }
  },
  "type": "object"
},
"secrets": {
  "unevaluatedProperties": true,
  "properties": {
    "foo": {
      "type": "string"
    }
  },
  "type": "object"
}
```

## Schema Inference

### infer

(since v3.0.0)

By default, the `type`, `properties`, and `items` of the schema are inferred
from the YAML value in the input values file.
Use `infer: false` to turn this off, to only rely on explicit `# @schema` annotations comments.

```yaml
myInferredValue: 123 # @schema enum: [123, 456]
myManualValue: 123 # @schema infer: false; enum: [123, 456]
```

```json
"myInferredValue": {
  "type": "integer",
  "enum": [123, 456]
},
"myManualValue": {
  "enum": [123, 456]
}
```

Inference is off by default for keys with [`$ref`](#ref) and for list items with [`itemRef`](#itemref),
as the value is usually only an example of what the referenced schema allows.
For example:

```yaml
port: 8080

portWithRef: 8080 # @schema $ref: $k8s/_definitions.json#/definitions/io.k8s.apimachinery.pkg.util.intstr.IntOrString
```

```json
"port": {
  "type": "integer"
},
"portWithRef": {
  "$ref": "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/master/v1.33.1/_definitions.json#/definitions/io.k8s.apimachinery.pkg.util.intstr.IntOrString"
}
```

For list items, and when using multiple values files, `infer` and `$ref` also
apply to the later values of that key, and a later value can turn inference
back on with `# @schema infer`.

With `--no-additional-properties`, a key with `$ref` and an object value
still gets `"unevaluatedProperties": false`.

Some edge cases are unsupported and produces errors or warning logs, such as:

- Using `infer: true` deep inside an object that has `infer: false` gives an error.
- Using `infer: true` inside an array when previous items have already been inferred gives a warning log.
- Using other `@schema` annotations deep inside an object that has `infer: false` gives a warning log.

## Hidden Instances

### hidden

This is a special annotation that removes the field from the generated schema. The `:true` part of `hidden:true` is optional.

```yaml
image:
  repository: nginx
  # @schema hidden: true
  pullSecret: my-secret
  # @schema hidden
  debug: false
```

```json
"image": {
  "type": "object",
  "properties": {
    "repository": {
      "type": "string"
    }
  }
}
```

When using multiple values files, `hidden` applies to that key in all of
the files, not only the file where the comment is written.
The same goes for `skipProperties` and [`mergeProperties`](#mergeproperties).
A later file can turn it off again with `# @schema hidden: false`.

```yaml
# values.yaml
# @schema hidden
internal:
  debug: false
```

```yaml
# values-dev.yaml
internal: # still hidden, because of the comment in values.yaml
  debug: true
```

Hiding an item in a list only hides that one item, and does not affect
lists in other files.
All items in a list share one schema, so an annotation on a key in one item
applies to that key in all items.

## Base URI, Anchors, and Dereferencing

### $id

String. [section 8.2.1](https://datatracker.ietf.org/doc/html/draft-bhutton-json-schema-00#section-8.2.1)

```yaml
image: # @schema $id: https://example.com/schema.json
  repository: nginx
  tag: latest
  pullPolicy: Always
```

```json
"image": {
  "$id": "https://example.com/schema.json",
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
```

### $ref

String. [section 8.2.3.1](https://datatracker.ietf.org/doc/html/draft-bhutton-json-schema-00#section-8.2.3.1)

```yaml
subchart: # @schema $ref: https://example.com/schema.json
  enabled: true
  name: subchart
  values:
    foo: bar
    bar: baz
```

```json
"subchart": {
  "$ref": "https://example.com/schema.json"
}
```

(since v3.0.0) The schema is not [inferred](#infer) from the value of a key with `$ref`.
Use `# @schema infer` to force-infer even when using `$ref`.

(since v1.9.0) When targeting JSON Schema Draft 7 or earlier
(e.g via `--draft 7` flag), and `$ref` is combined with other keywords,
such as with `# @schema infer; $ref: https://example.com/schema.json`,
then the resulting schema will use `allOf` like so:

```json
"subchart": {
  "allOf": [
    {
      "type": "object",
      "properties": {
        "enabled": {
          "type": "boolean"
        },
        "name": {
          "type": "string"
        },
        "values": {
          "type": "object",
          "properties": {
            "foo": {
              "type": "string"
            },
            "bar": {
              "type": "string"
            }
          }
        }
      }
    },
    {
      "$ref": "https://example.com/schema.json"
    }
  ]
}
```

### itemRef

(since v2.2.0)

This is a special annotation that apply [$ref](#ref) on items of an array.

```yaml
imagePullPolicy: [] # @schema itemRef: https://example.com/schema.json
```

```json
"imagePullPolicy": {
  "items": {
    "$ref": "https://example.com/schema.json"
  }
}
```

### $k8s alias

(since v1.9.0)

You can use `$ref: $k8s/...` as a shorthand for
`https://raw.githubusercontent.com/yannh/kubernetes-json-schema/refs/heads/master/{{ .K8sSchemaVersion }}/...`

To use that you must provide the `--k8s-schema-version` flag or `k8s-schema-version`
config. For example:

```bash
helm schema --values values.yaml --k8s-schema-version v1.33.1
```

```yaml
# values.yaml

memory: # @schema $ref: $k8s/_definitions.json#/definitions/io.k8s.apimachinery.pkg.api.resource.Quantity
```

```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "type": "object",
  "properties": {
    "memory": {
      "$ref": "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/refs/heads/master/v1.33.1/_definitions.json#/definitions/io.k8s.apimachinery.pkg.api.resource.Quantity"
    }
  }
}
```

### bundling

(since v1.9.0)

You can bundle referenced schemas, which will resolve the `$ref` and embeds the
result in `$defs`. To enable bundling, use the command-line flags:

- `--bundle` enables bundling (default: `false`)

- `--bundle-root /some/path` sets the root directory from which file `$ref` are
  allowed to read files from (default: current working directory, or the chart
  directory when passing chart directories as arguments)

- `--bundle-cache-min 24h` raises the minimum cache duration for downloaded
  schemas. Many schema stores return a short `Cache-Control` max-age (5 or 30
  minutes); this overrides it so cacheable schemas stay cached for at least the
  given duration. The value uses Go's
  [duration syntax](https://pkg.go.dev/time#ParseDuration) (e.g. `24h`, `30m`).
  An empty value (default) follows the server's caching headers, and responses
  the server marks as uncacheable are still not cached.

- `--bundle-without-id` works as a compatibility mode by disabling usage of
  `$id` and overriding `$ref` with syntax like `"$ref": "#/$defs/schema.json"`
  instead of retaining the original `$ref`. This is helpful for VSCode and
  other editors using Microsoft's JSON language server as that implementation
  [does not support the `$id` keyword](https://github.com/microsoft/vscode-json-languageservice/issues/224).

  Helm does support `$id`. So this setting is only for better editor
  integration.

- `--bundle-strip-schema auto|keep|drop` controls removal of `$schema` in
  the bundled subschemas (default: `auto`).
  Some implementations, such as CUE's JSON Schema importer,
  fail to parse nested `$schema`.

  - `auto` removes `$schema` from subschemas without `$id`
    (such as when using `--bundle-without-id`), as `$schema` is only allowed
    alongside `$id` in subschemas.
    It also removes redundant `$schema` when it uses the same draft as its
    parent schema.
  - `keep` keeps all `$schema` intact.
  - `drop` removes `$schema` from all subschemas, even when they use a
    different draft than the root schema.
    This improves compatibility, but may change how those subschemas are validated.

Bundling supports the following schemes:

```yaml
## HTTP & HTTPS
## NOTE: JSON or YAML parsing is based on the "Content-Type" response header (default: JSON)
# @schema $ref: http://example.com/schema.json
# @schema $ref: http://example.com/schema.yaml
# @schema $ref: https://example.com/schema.json
# @schema $ref: https://example.com/schema.yaml

## Local files
## NOTE: "file://" only supports absolute paths
## NOTE: JSON or YAML parsing is based on file extension (default: JSON)
# @schema $ref: file:///some/absolute/path.json
# @schema $ref: file:///some/absolute/path.yaml
# @schema $ref: /some/absolute/path.json
# @schema $ref: /some/absolute/path.yaml
# @schema $ref: some/relative/path.json
# @schema $ref: some/relative/path.yaml
# @schema $ref: ./some/relative/path.json
# @schema $ref: ./some/relative/path.yaml

## Local schema references are not bundled. They are kept as-is.
# @schema $ref: #/properties/foobar
```

## Meta-Data Annotations

### title and description

String. [section 9.1](https://json-schema.org/draft/2020-12/json-schema-validation#section-9.1)

```yaml
fullnameOverride: bar # @schema title: My title ; description: My description
```

```json
"fullnameOverride": {
  "title": "My title",
  "description": "My description",
  "type": "string"
},
```

### markdownDescription

String. [section 9.1](https://json-schema.org/draft/2020-12/json-schema-validation#section-9.1)

```yaml
labelSelector: app # @schema markdownDescription: Select on some labels, such as `app.kubernetes.io/name`
```

```json
"labelSelector": {
  "markdownDescription": "Select on some labels, such as `app.kubernetes.io/name`",
  "type": "string"
},
```

You can automatically copy `description` into `markdownDescription` for all fields
using the `--markdown-description` flag or `markdownDescription` config.
The flag/config value must be one of:

- `keep`: makes no changes, keeping explicit `markdownDescription` intact (default).
- `copy`: reuses `description` as `markdownDescription` when unset.
- `only`: same as `copy`, but also remove `description`.
- `drop`: remove all `markdownDescription` from final schema.

This will then apply to all subschemas across the entire generated schema file.

### helm-docs

(since v2.0.0)

Use description from <https://github.com/norwoodj/helm-docs> comments.
Must be enabled to be used via the `--use-helm-docs` flag.

```bash
helm schema --use-helm-docs
```

```yaml
# -- My description
fullnameOverride: bar
```

```json
"fullnameOverride": {
  "description": "My description",
  "type": "string"
},
```

The following helm-docs features are not supported:

- Helm-docs specific properties:

  - `# @default --`
  - `# @section --`
  - _etc._

- Detached comments. Meaning, comments that are not directly above the property.
  For example:

  ```yaml
  # fullnameOverride -- This works
  fullnameOverride: bar
  ```

  ```yaml
  fullnameOverride: bar

  # fullnameOverride -- This does not work. Helm-docs will see the comment,
  # but this schema plugin will not.
  ```

While this plugin supports helm-docs, helm-docs does not support this plugin.
So on comments above the field must have the `# @schema` comments
above the helm-docs description comment to avoid having the schema annotations
getting included in the description:

```yaml
# ✅ good:
# @schema maxLength:10
# -- My awesome nameOverride description
nameOverride: "myapp"

# ❌ bad:
# -- My awesome nameOverride description
# @schema maxLength:10
nameOverride: "myapp"
```

### examples

(since v2.1.0)

Array of JSON values. [section 9.5](https://json-schema.org/draft/2020-12/json-schema-validation#section-9.5)

```yaml
tag: "" # @schema examples: [v1.2.3, v1.2.3-beta1]
```

```json
"tag": {
  "examples": [
    "v1.2.3",
    "v1.2.3-beta1"
  ],
  "type": "string"
}
```

### default

Any YAML value. [section 9.2](https://json-schema.org/draft/2020-12/json-schema-validation#section-9.2)

```yaml
tolerations: [] # @schema default: [{key: foo, operator: Equal, value: bar, effect: NoSchedule}]
```

```json
"tolerations": {
  "default": [
    {
      "effect": "NoSchedule",
      "key": "foo",
      "operator": "Equal",
      "value": "bar"
    }
  ],
  "type": "array"
}
```

Omitting the value (`# @schema default`) reuses the field's own YAML value:

```yaml
replicas: 3 # @schema default
```

```json
"replicas": {
  "default": 3,
  "type": "integer"
}
```

Note the missing colon. `# @schema default:` is the explicit form with its value
left out, and stays an error.

Maps and lists are reused as well, which keeps `nodeSelector: {}` and
`tolerations: []` working without repeating them in the comment:

```yaml
nodeSelector: {} # @schema default
args: # @schema default
  - --verbose
```

```json
"nodeSelector": {
  "default": {},
  "type": "object"
},
"args": {
  "default": [
    "--verbose"
  ],
  "type": "array",
  "items": {
    "type": "string"
  }
}
```

A property marked [`hidden`](#hidden) is kept out of the reused value too, so
the shorthand cannot put back what you removed.
This includes properties marked hidden in another values file, while a
property unhidden with `hidden: false` in a later file is kept.

`skipProperties` is different: it only drops the properties
from the generated schema, and the reused value still carries what the YAML
defines. That is what makes it useful with [`$ref`](#ref): the `$ref` supplies
the schema, and `default` keeps your chart's own value:

```yaml
resources: # @schema default
  limits:
    cpu: 100m
  token: s3cr3t # @schema hidden
podLabels: # @schema skipProperties; default
  app: nginx
```

```json
"resources": {
  "default": {
    "limits": {
      "cpu": "100m"
    }
  },
  "type": "object",
  "properties": {
    "limits": {
      "type": "object",
      "properties": {
        "cpu": {
          "type": "string"
        }
      }
    }
  }
},
"podLabels": {
  "default": {
    "app": "nginx"
  },
  "type": "object"
}
```

### readOnly

Boolean. [section 9.4](https://json-schema.org/draft/2020-12/json-schema-validation#section-9.4)

The `:true` part of `readOnly:true` is optional.

```yaml
image:
  repository: "nginx" # @schema readOnly:true
  tag: "latest" # @schema readOnly
```

```json
"image": {
  "properties": {
    "repository": {
      "readOnly": true,
      "type": "string"
    },
    "tag": {
      "readOnly": true,
      "type": "string"
    }
  },
  "type": "object"
}
```

<a id="deprecated"></a>

### deprecated and deprecationMessage

Boolean or string. [section 9.3](https://json-schema.org/draft/2020-12/json-schema-validation#section-9.3)

Both `deprecated` and `deprecationMessage` mark the instance as deprecated. A custom value supplied to either annotation is used as the `deprecationMessage`.
The `:true` part of `deprecated:true` is optional. `deprecated:true` and `deprecated` use `"Deprecated"` as the message, while `deprecated:false` clears the message and leaves the instance not deprecated.

```yaml
replicas: 2 # @schema deprecated:true
scale: 1 # @schema deprecated
oldImage: nginx # @schema deprecated: Use the image value instead
legacyMode: false # @schema deprecationMessage: Use the mode value instead
enabled: true # @schema deprecated:false
```

```json
"replicas": {
  "deprecated": true,
  "deprecationMessage": "Deprecated",
  "type": "integer"
},
"scale": {
  "deprecated": true,
  "deprecationMessage": "Deprecated",
  "type": "integer"
},
"oldImage": {
  "deprecated": true,
  "deprecationMessage": "Use the image value instead",
  "type": "string"
},
"legacyMode": {
  "deprecated": true,
  "deprecationMessage": "Use the mode value instead",
  "type": "boolean"
},
"enabled": {
  "type": "boolean"
}
```

## Schema Composition

Keywords for Applying Subschemas With Logic. Field `"type"` is dropped and you MUST declare it as part of the schema provided for the keyword.

### allOf

Non-empty YAML array. Each item of the array MUST be a valid Schema. [section 10.2.1.1](https://datatracker.ietf.org/doc/html/draft-bhutton-json-schema-00#section-10.2.1.1)

```yaml
image:
  digest: sha256:1234567890 # @schema allOf: [{type: string}, {minLength: 14}]
```

```json
"image": {
  "properties": {
    "digest": {
      "allOf": [
        {
          "type": "string"
        },
        {
          "minLength": 14
        }
      ]
    }
  },
  "type": "object"
}
```

### anyOf

Non-empty YAML array. Each item of the array MUST be a valid Schema. [section 10.2.1.2](https://datatracker.ietf.org/doc/html/draft-bhutton-json-schema-00#section-10.2.1.2)

```yaml
cluster:
  enabled: true
  nodes: 3 # @schema anyOf: [{type: number, multipleOf: 3}, {type: number, multipleOf: 5}]
```

```json
"cluster": {
  "properties": {
    "enabled": {
      "type": "boolean"
    },
    "nodes": {
      "anyOf": [
        {
          "multipleOf": 3,
          "type": "number"
        },
        {
          "multipleOf": 5,
          "type": "number"
        }
      ]
    }
  },
  "type": "object"
}
```

### oneOf

Non-empty YAML array. Each item of the array MUST be a valid Schema. [section 10.2.1.3](https://datatracker.ietf.org/doc/html/draft-bhutton-json-schema-00#section-10.2.1.3)

```yaml
MY_SECRET:
  ref: "secret-reference-in-manager"
  version: # @schema oneOf: [{type: string}, {type: number}]
```

```json
"MY_SECRET": {
  "properties": {
    "ref": {
      "type": "string"
    },
    "version": {
      "oneOf": [
        {
          "type": "string"
        },
        {
          "type": "number"
        }
      ]
    }
  },
  "type": "object"
}
```

### not

YAML object. MUST be a valid Schema. [section 10.2.1.4](https://datatracker.ietf.org/doc/html/draft-bhutton-json-schema-00#section-10.2.1.4)

```yaml
image:
  tag: latest # @schema not: {type: object}
```

```json
"image": {
  "properties": {
    "tag": {
      "not": {
        "type": "object"
      }
    }
  },
  "type": "object"
}
```

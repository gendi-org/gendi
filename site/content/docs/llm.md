---
title: Notes for AI Agents
weight: 9
description: "Everything an agent needs to write a GenDI configuration correctly, in short form — also served verbatim at /llms.txt."
---

Short, stable facts about GenDI for tooling and assistants. The same text is
served at `https://gendi.dev/llms.txt`, so an agent can read it in one fetch
instead of crawling this documentation.

The project is `GenDI`; the module, the command and the config file are all
lowercase `gendi`.

## Schema

`gendi.schema.json` in the repository root is the machine-readable contract for
a config file — validate a generated config against it before running the
generator. A test keeps it in step with the loader, so what it rejects, the
loader rejects. Editors get the same checking from a first line of:

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/gendi-org/gendi/master/gendi.schema.json
```

Anything the schema accepts can still fail generation for reasons it cannot
see — unknown service IDs, type mismatches against the real Go signatures,
dependency cycles. Those are reported with the offending line and a caret.

## CLI

Each project builds its own generator, a `main` package in the module:

```go
// tools/gendi/main.go
package main

import (
	"flag"

	"github.com/gendi-org/gendi/cmd"
)

func main() {
	cmd.MustRun(flag.CommandLine, nil, cmd.BuiltinSelectablePasses())
}
```

```bash
go get -tool ./tools/gendi   # once, per module
go tool gendi --config=gendi.yaml --out=./di --pkg=di
```

The second argument of `cmd.MustRun` holds the passes that always run, the
third the passes that `--enable-pass` selects. The stock binary selects only
`expose-all`. The project registers the pass for its logging library:
`stdlib.NewSLogPass()` or `zap.NewNamedLoggerPass()` from
`github.com/gendi-org/gendi/modules/zap`. Each gives a service with the tag
`logger` and a `channel` attribute its own logger in place of `@logger`.
Do not give the generator its own `go.mod`.

Flags: `--config`, `--out`, `--pkg`, `--container`, `--build-tags`, `--enable-pass`, `--verbose`.

Use `--build-tags=foo`, `--build-tags=foo,bar`, or `--build-tags='foo && bar'`.
GenDI uses all tags for type resolution and requires all of them in the
generated file. Use one separator throughout the list. GenDI rejects
empty entries, parentheses, `!`, and `||`.

`go tool gendi fmt [-l] [-w] [-d] [file ...]` formats config files in the
canonical layout, like gofmt. Each generator built around `cmd.Run` has
this subcommand. `-l` lists the files that
change, `-w` writes them, `-d` prints a diff; with no flag it prints the
result, and with no file it reads the standard input. It does not follow `imports`. It changes only the
layout and keeps each comment. The layout:

- sections in the order `imports`, `parameters`, `tags`, `services`;
- `_default` first; services and parameters otherwise keep their order;
- service fields in the order `alias`, `decorates`, `decoration_priority`,
  `type`, `constructor`, `shared`, `public`, `autoconfigure`, `tags`;
  `func`/`method` before `args`;
- block style, 2 spaces of indent, strings in double quotes;
- each tag of a service on one line: `- "name"`, or
  `- { name: "name", attr: value }`;
- one blank line between services, none inside a service.

## YAML Syntax

GenDI rejects unknown fields in configuration objects and reports the
location of the key. Parameter names, service IDs, tag names, and service tag
attributes can have custom names. Each custom name must be a YAML string:
quote a key such as `404`, `true`, or `~`, or GenDI rejects it.

Use a YAML sequence for `constructor.args`, even for one argument.
For zero arguments, omit `args` or use `args: []`.

Each item can use one of these forms.

- `@service.id` service reference. GenDI passes assignable values directly.
  For distinct slice types with identical element types, GenDI preserves the
  original array and nil slices. For different but assignable element types,
  GenDI copies the elements into a new slice.
- `@.inner` inner service (decorators only)
- `%param.name%` parameter
- `!tagged:tag.name` tagged injection; the parameter type selects the shape:
  `[]T`, `map[string]T` or `iter.Seq2[string, T]` (key and service, in order).
  Map and sequence keys are `string` only
- `!spread:@service` expands a slice from a service
- `!spread:!tagged:tag` expands a tagged collection
- `!spread:!go:pkg.Symbol` expands a slice from a Go variable such as `os.Args`
- `!spread:!field:@service.Field` expands a slice from a service field
- `!spread:!field:!go:pkg.Symbol.Field` expands a slice from a field of a Go variable
- `!go:pkg.Symbol` passes a Go variable or constant (e.g. `!go:os.Stdout`).
  The parameter type must accept the value. For an interface parameter,
  an untyped constant must fit its default Go type.
- `!field:@service.Field` field access on service (e.g. `!field:@config.Host`)
- `!field:!go:pkg.Symbol.Field` field access on Go symbol (e.g. `!field:!go:http.DefaultClient.Timeout`)
- literal scalars (string/int/float/bool/null). Numeric literals and untyped
  `!go:` constants follow Go assignment rules. An integer target accepts
  `5.0`. A `float32` accepts `0.1`. The standard parameter caster rejects
  both conversions for numeric parameter values. GenDI reads YAML floats
  as `float64`. For an integer target, it emits the full integer value.
  For `time.Duration`, use a duration string or an integer number of
  nanoseconds as the YAML literal.

Use the same `GOARCH` for generation and compilation. GenDI checks integer
constants against the type sizes of the target architecture.

YAML anchors, aliases, and merge keys (`<<`) work at all levels of a file.
An explicit key overrides a merged key. Anchors do not cross imports.

Method constructors are configured via the `constructor.method` field
(`method: "@factory.Create"`), not as a constructor argument.

`$this.` in `type` and `func` fields, a tag's `element_type`, `!go:` arguments,
and `!field:!go:` arguments resolves to the Go package path of the config file.
This also applies to `!spread:!go:$this.Parts` and `!spread:!field:!go:$this.Defaults.Parts`.
The `method` field takes no `$this` — it addresses a service, not a package. A config file
outside a Go module cannot use `$this`: generation fails with
`resolve $this: no go.mod found` at the value.

A module import (`example.com/lib/gendi.yaml`) needs the module in `go.mod`.
`go mod tidy` removes a module that no package imports, and then generation
fails with `no module required by .../go.mod provides it`. For a module that
holds only a `gendi.yaml`, give it a `doc.go` and add `import _ "example.com/lib"`
to `tools/gendi/main.go`.

Imports support `exclude`:
```yaml
imports:
  - path: "./services/*.yaml"
    exclude:
      - "./services/test_*.yaml"
```

## Service Defaults

An alias (`alias: "@target"` or the `"@target"` shorthand) cannot define
`shared`, `autoconfigure`, or `tags` (not even `tags: []`); put them on the
target.

`services._default` sets the default `shared`, `public`, and `autoconfigure`
flags for the services of the same file (per file; not inherited across
imports). Any other field in `_default` is an error. Built-in defaults:
`shared: true`, `public: false`, `autoconfigure: true`.

The output package must be able to name the types in the generated code of
each reachable service: return types, type arguments of constructors, defined
types of `%param%` arguments, and element types of converted slices. GenDI
expands an inaccessible alias. A private type needs an exported alias.

## Parameters

Declared as plain scalar defaults (no `type` field; null and mapping values
rejected):
```yaml
parameters:
  port: 8080
  timeout: "5s"
```

The target type is contextual — taken from each constructor argument. One
parameter may be injected as different types at different sites. Supported
targets: `string`, `bool`, all int/uint widths, `float32`, `float64`,
`time.Duration`, `time.Time`, and named types over those (static conversion
is generated). `uintptr` unsupported.

Runtime split: `Provider.Lookup(name) (any, error)` returns the raw value;
`parameters.Caster` (`StandardCaster` by default, override via
`With<Container>ParameterCaster`) converts it per injection site. Generated
code calls both through the `parameters.Resolver` facade struct:
`c.paramsResolver.Int("port")`. Unsupported
targets and non-convertible defaults fail at generation time; runtime
provider values are checked at construction with parameter name, service ID,
argument index, raw and target types in the error.

For `int`, `uint`, and named types with these underlying types, GenDI
checks defaults against the range of the target architecture.

## Tagged Collections

- If you omit `element_type`, GenDI selects an element type from all
  consumers of the tag. Consumer order does not matter. Each tagged service
  must be assignable to that type. Each slice must accept its values.
  Maps and sequences require the exact type. If multiple types qualify,
  GenDI prefers the type that all tagged services have. It breaks ties by
  fully qualified type name.
- GenDI can reuse an accessible alias of the element type from another
  consumer of the same tag.
- If only a type outside that set works, declare it with `element_type`.
  Public tags and tags with `autoconfigure: true` require `element_type`.
- Key of a service in a map or a sequence: the tag attribute `id` (reserved,
  a non-empty string); without it, the ID of the service that declares the tag
- Differs from Symfony: there is no `index_by` on the consumer and no
  `default_index_method`/`#[AsTaggedItem]`. The key attribute is always `id`
  on the tag entry
- A decorator keeps the key of the base service (Symfony semantics): an entry
  of the outermost decorator without `id` is keyed by the decorated ID. This
  includes autoconfigured entries. A decorated alias gives the alias ID. An
  inner decorator of a chain is keyed by its own ID
- Keys must be unique per tag when a map or a sequence consumes the tag, or
  when the tag is public. A duplicate is a generation error
- Each tag entry is one element: a service that declares a tag twice (two
  `id` values) appears under both keys
- Order of a slice and a sequence: descending by `sort_by` (integer
  attribute), then by service ID, then by key. `sort_by: id` is an error
- Collections are built eagerly: one error before the consumer runs;
  iteration never builds services
- A public tag generates
  `GetTaggedWith<Tag>() (iter.Seq2[string, T], error)` and
  `MustTaggedWith<Tag>()`; use `maps.Collect` for a map
- Supply all type arguments for a generic type or alias in `element_type`

## Spread Rules

- `!spread:!tagged:name` needs no tag declaration. If no service has that tag,
  the constructor receives zero variadic arguments.
- Use at most one `!spread:` per constructor call. The YAML loader rejects
  nested `!spread:` operators.
- Put the spread last. Do not pass other values to the same variadic parameter.
- For a parameter of type `...T`, the argument must supply a slice.
  Go must allow assignment of a variable or field to `[]T`.

## Decorator Rules

- `decorates: <id>` wraps `<id>`; `@.inner` in the args receives the wrapped
  service. `<id>` becomes an alias to the outermost decorator
- A higher `decoration_priority` is the outer decorator: decorators are
  applied in ascending priority. Symfony uses the reverse order. Default `0`;
  on a tie, the lower service ID is applied first
- The tags of the decorated service move to the outermost decorator
  (Symfony semantics). A tagged collection gets the decorated instance, not
  the inner one
- A tag that the outermost decorator declares replaces all entries of the
  decorated service with the same tag name: a tag on both gives one element
- Each decorator keeps its own tags. An inner decorator of a chain keeps
  them too (Symfony moves them to the outermost decorator)
- A decorated alias moves no tags: its target keeps them
- The outermost decorator is keyed by the decorated ID in a map or a
  sequence. See "Tagged Collections"

## Pruning

Public services (and public tags) are the generation roots. Services
unreachable from a root are dropped after validation, together with the
parameters only they injected. `--enable-pass=expose-all` makes everything
public and disables pruning.

## Generated Container API

```go
var DefaultContainerParameters *parameters.ProviderMap // injected YAML defaults; omitted when none survive pruning
func NewContainer(params parameters.Provider, opts ...ContainerOption) *Container
func (c *Container) GetServiceName() (ServiceType, error)
func (c *Container) MustServiceName() ServiceType
func WithContainerErrorHandler(handler func(serviceName string, err error)) ContainerOption
func WithContainerParameterCaster(caster parameters.Caster) ContainerOption
```

`NewContainer(nil)` uses `DefaultContainerParameters`, or
`parameters.ProviderNullInstance` when it is absent. Parameters no surviving
service injects are pruned from the defaults after unreachable services are
pruned; the variable is emitted only when at least one remains.
Available providers: `NewProviderMap`, `NewProviderStructTag` (`di-param`
struct tags), `NewProviderComposite` (last provider holding a name wins),
`NewProviderNull`.

## Generated File Conventions

- Generated files are `*_gen.go`
- Banner: `// Code generated by gendi; DO NOT EDIT.`

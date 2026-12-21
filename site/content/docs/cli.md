---
title: CLI
weight: 3
description: "The generator's flags, the built-in selectable pass, the go:generate line that keeps a container in sync, and the fmt subcommand that formats configs."
---

```bash
go tool gendi [flags]
```

| Flag | Description | |
|------|-------------|---|
| `--config string` | Root YAML configuration file | required |
| `--out string` | Output directory or file | required |
| `--pkg string` | Go package name | required |
| `--container string` | Container struct name | default `Container` |
| `--build-tags string` | Go build tags separated by commas or && | [All tags are required](#build-tags) |
| `--enable-pass value` | Enable a specific compiler pass (can be specified multiple times) | |
| `--verbose` | Verbose logging | prints the path of the file that was written |

A successful run is otherwise silent.

The generator writes the output to a temporary file in the same directory and
then renames it. A failed run exits with status 1 and does not change the
existing output file.

## Build Tags

Use one tag (`--build-tags=integration`) or a list of tags. Use the same
separator throughout the list. GenDI accepts commas or `&&` with optional
spaces. Quote the value if it contains spaces or `&&`.

Both `--build-tags=foo,bar` and `--build-tags='foo && bar'` select the same
files for type resolution. GenDI writes `//go:build foo && bar` so that Go
includes the container only when both tags apply. Build the package with
`go build -tags=foo,bar`.

Each tag must contain only letters, digits, underscores, or periods.
GenDI rejects empty entries, parentheses, `!`, and `||`. If you omit the flag
or pass an empty value, GenDI adds no build constraint.

## Selectable Passes

The stock binary ships one selectable pass; an unknown name is an error
raised before generation starts:

| `--enable-pass` | Effect |
|-----------------|--------|
| `expose-all` | Marks every service public, so each one gets a getter. For test containers — it overrides explicit `public: false` and disables unreachable-service pruning |

The stock binary has no pass for a logging library. `stdlib.NewSLogPass()` and a
pass of your own run only in your own generator binary — see
[Building a Custom Generator](embedding.md).

## Examples

```bash
# Generate into a directory
go tool gendi --config=gendi.yaml --out=./di --pkg=di

# Generate a specific file
go tool gendi --config=gendi.yaml --out=./di/container_gen.go --pkg=di

# Resolve types under a build tag, and emit it as the file's //go:build header
go tool gendi --config=gendi.yaml --out=./di --pkg=di --build-tags=integration
```

Keeping the command next to the package it writes is what makes regeneration
routine:

```go
//go:generate go tool gendi --config=gendi.yaml --out=./di --pkg=di
```

## Format Configs

```bash
go tool gendi fmt [flags] [file ...]
```

A [custom generator](embedding.md) built around `cmd.Run` has the `fmt`
subcommand with no change to its code.

| Flag | Description | |
|------|-------------|---|
| `-l` | List the files that fmt changes | the exit status is 0 also when the list is not empty: in CI, check that the output is empty |
| `-w` | Write the result to the file instead of the standard output | the file keeps its mode, and a symlink stays a symlink |
| `-d` | Print a diff instead of the formatted config | unified format; `patch -p0` applies it |

With no flag, `fmt` prints the formatted config. With no file, it reads the
standard input, and `-w` is then an error. `fmt` takes files, not
directories. It does not follow `imports`: an imported config, for example one
from another module, stays as it is.

`fmt` changes only the layout. The result decodes to the same value as the
source and keeps each comment. If it cannot keep this guarantee, `fmt` reports
an error and does not change the file. A second run on a formatted file gives
the same file.

### The Canonical Layout

- **Sections** come in the order `imports`, `parameters`, `tags`, `services`,
  with one blank line between them.
- **Services** keep the order of the source, but `_default` goes first.
  Parameters keep the order of the source.
- **The fields of a service** come in this order: `alias`, `decorates`,
  `decoration_priority`, `type`, `constructor`, `shared`, `public`,
  `autoconfigure`, `tags`. Thus the first line tells if the entry is an alias,
  a decorator, or a service.
- **Other mappings of the schema** also have a fixed order: `func` or
  `method`, then `args` in a constructor; `path`, then `exclude` in an import;
  `element_type`, `sort_by`, `public`, `autoconfigure` in a tag declaration.
  A merge key `<<` goes first. A key that the schema does not know goes last,
  in the order of the source.
- **Each tag of a service is on one line.** A tag with only a name is a
  string. A tag with attributes is a flow mapping, with a space after `{`
  and before `}`: `name` first, then the attributes in the order of the
  source. A comment inside a multi-line tag moves above the line of the tag.
- **Collections** use the block style with an indent of 2 spaces. An empty
  `[]` or `{}` stays.
- **Strings** get double quotes. Numbers, booleans, and null keep the text of
  the source. A plain key stays plain, and a quoted key gets double quotes.
  A block scalar (`|`, `>`) keeps its style and gets the new indent.
- **Blank lines:** one between two services, none inside a service. In other
  places, a blank line of the source stays, and two or more blank lines
  become one.
- **Comments** keep their text. A comment block above an entry moves with the
  entry. A block that has a blank line after it, for example a banner over a
  group of services, keeps the blank line. The header of the file stays at the
  top, and the comments at the end of the file stay at the end. A comment at
  the end of a line gets two spaces before the `#`.
- **Anchors and aliases** stay. The fixed order of keys can put an alias
  above its anchor; see
  [Troubleshooting](troubleshooting.md#the-canonical-layout-puts-alias-x-above-its-anchor).

For example, for this config:

```yaml
services:
  # Handlers
  # ========

  handler.users:
    public: true
    tags: [{name: http.route, path: /users}]
    constructor:
      args: ['@user.service']
      func: "$this.NewUsersHandler"
  _default:
    public: false
parameters:
  page_size: 20
```

`go tool gendi fmt gendi.yaml` prints:

```yaml
parameters:
  page_size: 20

services:
  _default:
    public: false

  # Handlers
  # ========

  handler.users:
    constructor:
      func: "$this.NewUsersHandler"
      args:
        - "@user.service"
    public: true
    tags:
      - { name: "http.route", path: "/users" }
```

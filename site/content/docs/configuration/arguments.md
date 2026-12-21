---
title: Arguments
weight: 4
description: "How a single argument is spelled: service and parameter references, tagged collections, the spread operator and the $this token."
---

## Special Tokens

### The `$this` Token

`$this` is replaced with the Go package path of the config file's directory,
found by walking up to the nearest `go.mod` and computing the path relative
to the module root. Every file resolves its own `$this`, so an imported
config anchors at its own location, not at the importing file's. When the
directory is not in a Go module, each value that uses `$this` is an error with
the position of that value. A config without `$this` needs no module.

**Use in `type` field** — anywhere in the type expression:
```yaml
services:
  logger:
    type: "*$this.Logger"  # → *github.com/myapp/log.Logger
    # also []$this.Handler, map[string]$this.Route, chan $this.Event
```

**Use in `func` field** — at the start of the path, and inside generic type
arguments:
```yaml
services:
  logger:
    constructor:
      func: "$this.NewLogger"  # → github.com/myapp/log.NewLogger

  pool:
    constructor:
      func: "$this.NewPool[$this.Message]"
```

**Use in `method` field:**
```yaml
services:
  child:
    constructor:
      method: "@factory.CreateChild"  # → factory.CreateChild (no $this needed)
```

**Use in `!go:` arguments:**
```yaml
services:
  logger:
    constructor:
      func: "$this.NewLogger"
      args:
        - "!go:$this.DefaultLevel"  # → !go:github.com/myapp/log.DefaultLevel
```

**Use in `!field:!go:` arguments:**
```yaml
services:
  server:
    constructor:
      func: "$this.NewServer"
      args:
        - "!field:!go:$this.DefaultConfig.Host"  # → !field:!go:github.com/myapp.DefaultConfig.Host
```

**Benefits:**
- Eliminates repetitive package paths
- Makes configuration more portable
- Clearer intent (local vs external types)

### Go References

Use `!go:pkg.Symbol` to pass a Go variable or constant from a package.
For a variable or a typed constant, Go must allow assignment to the parameter.
For an untyped constant, GenDI also checks whether the parameter type can
represent the value. For an interface parameter, Go first converts the
constant to its default type.

A `byte` parameter accepts `!go:math.MaxUint8` (255). GenDI rejects
`!go:math.MaxUint16` (65535) at the argument location in the YAML file.

### Service References

Reference other services using `@service_id`:

```yaml
services:
  database:
    constructor:
      func: "db.New"

  repository:
    constructor:
      func: "repo.New"
      args:
        - "@database"  # Injects database service
```

GenDI passes a service directly if Go permits assignment to the parameter.
For two distinct slice types, GenDI also checks the element types.

- If the element types are identical, GenDI converts the slice without a copy.
  The result shares the original array. A nil slice stays nil.
- If the element types differ but Go permits assignment of each element,
  GenDI copies the elements into a new slice.
- If Go rejects the element assignment, GenDI rejects the reference.

### Parameter References

Reference parameters using `%param_name%`:

```yaml
parameters:
  db_dsn: "postgres://localhost/app"

services:
  database:
    constructor:
      func: "db.New"
      args:
        - "%db_dsn%"  # Injects parameter value
```

### Tagged References

Reference tagged service collections using `!tagged:tag_name`:

```yaml
services:
  server:
    constructor:
      func: "server.New"
      args:
        - "!tagged:handler"  # Injects []Handler
```

The type of the parameter selects the shape: `[]T`, `map[string]T` (the
services by key) or `iter.Seq2[string, T]` (pairs of key and service, in
order). See [Collection Shapes](./tags.md#collection-shapes) and
[Keys](./tags.md#keys).

### Inner Service Reference

Reference the decorated service using `@.inner` (decorators only):

```yaml
services:
  decorator:
    decorates: "base_service"
    constructor:
      func: "decorator.New"
      args:
        - "@.inner"  # The service being decorated
```

`@.inner` must be passed directly as an argument. Composed forms such as `!spread:@.inner` and `!field:@.inner.Field` are invalid.

### Spread Operator

Prefix a slice argument with `!spread:` to pass its elements to a variadic
parameter. The slice can come from a service, a tagged collection, a Go
variable, or a field of a service or Go variable.

For a parameter of type `...T`, Go must allow assignment of the variable
or field to `[]T`. A direct [service reference](#service-references) also
supports slice conversion.

GenDI resolves `$this` in both `!spread:!go:$this.Parts` and
`!spread:!field:!go:$this.Defaults.Parts` relative to the file that contains
the argument.

```yaml
services:
  server:
    constructor:
      func: "server.New"  # func New(handlers ...Handler)
      args:
        - "!spread:!tagged:handler"  # Unpacks []Handler into ...Handler
```

**Spread with service reference:**
```yaml
services:
  handlers:
    constructor:
      func: "app.GetHandlers"  # Returns []Handler

  server:
    constructor:
      func: "server.New"  # func New(handlers ...Handler)
      args:
        - "!spread:@handlers"  # Unpacks handlers into ...Handler
```

**Spread Rules:**
- Use at most one `!spread:` per constructor call. The YAML loader rejects
  nested `!spread:` operators.
- Put the spread last. Do not pass other values to the same variadic parameter.

## Argument Syntax

Constructor arguments support multiple syntaxes:

| Syntax | Type | Example |
|--------|------|---------|
| `@service.id` | [Service reference](#service-references) | `@database` |
| `@.inner` | Inner service | `@.inner` (decorators only) |
| `%param.name%` | Parameter | `%db_dsn%` |
| `!tagged:tag` | Tagged collection: `[]T`, `map[string]T` or `iter.Seq2[string, T]` | `!tagged:handler` |
| `!spread:@service` | Expand a service slice once | `!spread:@handlers` |
| `!spread:!tagged:tag` | Expand a tagged slice once | `!spread:!tagged:middleware` |
| `!spread:!go:pkg.Symbol` | Expand a slice from a Go variable | `!spread:!go:os.Args` |
| `!spread:!field:@service.Field` | Expand a slice from a service field | `!spread:!field:@command.Args` |
| `!spread:!field:!go:pkg.Symbol.Field` | Expand a slice from a field of a Go variable | `!spread:!field:!go:go/build.Default.ReleaseTags` |
| `!go:pkg.Symbol` | [Go variable or constant](#go-references) | `!go:os.Stdout` |
| `!field:@service.Field` | Service field access | `!field:@config.Host` |
| `!field:!go:pkg.Symbol.Field` | Go symbol field access | `!field:!go:http.DefaultClient.Timeout` |
| `"string"` | String literal | `"localhost"` |
| `123` | Integer literal | `8080` |
| `45.6` | Float literal | `3.14` |
| `true`/`false` | Boolean literal | `true` |
| `null` | Null literal | `null` |

> **Note:** `@service.Method` is not a constructor argument — a method
> constructor is configured via the `constructor.method` field
> (`method: "@factory.Create"`). Used as an argument, `@factory.Create` would
> be parsed as a plain reference to a service whose ID is `factory.Create`.

### Type Compatibility

GenDI validates argument types at generation time:

- Service references must permit direct assignment or [slice conversion](#service-references)
- Parameters use the [parameter caster](./parameters.md#lookup-and-casting)
- Tagged collections must match the element type of the slice, map or
  sequence
- GenDI applies the same Go assignment rules to numeric literals and
  untyped constants from [Go references](#go-references).

For example, a `byte` accepts `5.0` because its value is an integer.
A `float32` accepts `0.1` because Go permits rounding to a finite value.
The standard parameter caster rejects both conversions for numeric
parameter values.

For `int`, `uint`, and `uintptr`, GenDI uses the type sizes of the target
architecture. This also applies when Go assigns an untyped integer to
an interface as an `int`. Set `GOARCH` to the same value for generation
and compilation.

For a `time.Duration` parameter, use a duration string such as `"5s"`
or an integer number of nanoseconds as the YAML literal.

GenDI reads a YAML float as a `float64`. It checks the decimal value
that it emits in Go. For an integer target, GenDI preserves the full
integer value of that `float64`. Use a Go constant if the original value
needs more precision than a `float64` can provide.

### Variadic Arguments

Variadic constructors accept multiple arguments:

```yaml
services:
  logger:
    constructor:
      func: "log.New"

  named_logger:
    constructor:
      method: "@logger.With"  # func With(args ...any) Logger
      args:
        - "channel"  # First variadic arg
        - "database"  # Second variadic arg
```

Generated code:
```go
return logger.With("channel", "database"), nil
```

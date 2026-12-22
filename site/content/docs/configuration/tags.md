---
title: Tags
weight: 8
description: "Collecting services by tag into a typed slice, map or sequence, keying and sorting them by attribute, and autoconfiguring tags across a configuration."
---

Tags enable collecting multiple services that implement a common interface.

GenDI loads `github.com/gendi-org/gendi/stdlib` for both declared and
implicit tags, even if only a compiler pass uses a tag. The target module
must resolve this package. You can add GenDI as a tool dependency for this
purpose.

GenDI converts each tag into a service that uses `stdlib.MakeSeq2` to
produce a sequence of keys and services. The generator inlines the call,
so the generated file does not import `stdlib`. Each consumer converts the
sequence to the [shape](#collection-shapes) of its parameter.

## Tag Definition

```yaml
tags:
  handler:
    # Optional: Element type inferred from usage if omitted
    element_type: "github.com/myapp.Handler"

    # Optional: Sort by tag attribute
    sort_by: "priority"

    # Optional: Generate public tag getter
    public: true

    # Optional: Auto-tag services implementing the interface
    autoconfigure: true
```

## Tag Attributes

- **`element_type`**: Go type of tagged services (required when `public: true` or `autoconfigure: true`).
  Specify a type that can hold values, not a type constraint. Supply all type
  arguments for a generic type or alias
- **`sort_by`**: Attribute name for sorting (incompatible with `autoconfigure`;
  cannot be `id`)
- **`public`**: Generate a public getter for the tagged collection. The getter
  returns a sequence of key and service
- **`autoconfigure`**: Automatically tag every service whose type is assignable
  to `element_type`

## Declared and Implicit Tags

A tag does not have to be declared: referencing a name from a service's `tags`
list or from a `!tagged:` argument creates it implicitly. Declaring a tag is
what buys the optional behaviour — only a declared tag can set
`element_type`, `sort_by`, `public`, or `autoconfigure`.

`!spread:!tagged:name` can also create an implicit tag. If no service has
that tag, the constructor receives zero variadic arguments.

If you omit `element_type`, GenDI considers the element types of all
[constructor parameters](#collection-shapes) that consume the tag.
The order of the consumers and their service IDs do not affect the choice.
GenDI selects a type that meets all three conditions.

- Each tagged service must be assignable to the selected type.
- The selected type must be assignable to the element type of each slice.
- Each map and sequence must have the selected type as its element type.

If `*HandlerA` implements `Handler`, GenDI selects `*HandlerA` for
`[]Handler` and `map[string]*HandlerA`. Every service with this tag must
then supply a `*HandlerA`.

If multiple types meet all three conditions, GenDI prefers the type that all
tagged services have. For example, two constructors request `[][]byte` and
`[]json.RawMessage`. If each tagged service is a `[]byte`, GenDI selects
`[]byte`. A third constructor that requests `[]any` then gets `[]byte` values.

If a tie remains, GenDI chooses the first type in alphabetical order by
fully qualified type name. Two interfaces with the same methods can tie.

GenDI only considers types that a consumer requests. For example, suppose
that two constructors request `[]io.Reader` and `[]io.Writer`. Neither
interface satisfies the other. Set `element_type` to `io.ReadWriter` if
each tagged service implements both interfaces.

The output package must be able to name the element type, unless only
unreachable services use the tag. GenDI can use an accessible alias from one
consumer for another consumer of the same tag. For example, if `Public` is an
alias for `hidden`, GenDI can use `[]Public` for both `[]hidden` and
`[]Public`. If the output package cannot import an alias from an `internal`
package, GenDI uses the type that the alias names.

An anonymous struct with a private field belongs to the package that declares
the field. To use it in another package, give it an exported alias. Use that
alias in a constructor parameter or in `element_type`. If a tagged constructor
returns that same struct, GenDI also uses the alias for the service getter.

If a tag has no consumers and you omit `element_type`, GenDI skips the tag.
A public tag and a tag with `autoconfigure: true` always require an explicit
`element_type`.

## Tagged Services

Each tag entry is either a string (shorthand for `{name: "..."}`) or a mapping with `name` and optional attributes:

```yaml
services:
  handler1:
    constructor:
      func: "github.com/myapp.NewHandler1"
    tags:
      - { name: "handler", priority: 100 }

  handler2:
    constructor:
      func: "github.com/myapp.NewHandler2"
    tags:
      - { name: "handler", priority: 200 }

  handler3:
    constructor:
      func: "github.com/myapp.NewHandler3"
    tags:
      - "handler"  # string shorthand — no attributes

  server:
    constructor:
      func: "github.com/myapp.NewServer"
      args:
        # Receives []Handler ordered by service ID
        # (the handler tag declares no sort_by)
        - "!tagged:handler"
```

An alias cannot have tags: put them on the target service, as in Symfony.

## Collection Shapes

`!tagged:name` has one syntax. The type of the target parameter selects the
shape of the collection:

| Parameter type | The constructor receives |
|----------------|--------------------------|
| `[]T` | the services, in collection order |
| `map[string]T` | the services by [key](#keys) |
| `iter.Seq2[string, T]` | pairs of key and service, in collection order |

```yaml
services:
  router:
    constructor:
      func: "github.com/myapp.NewRouter"  # func NewRouter(routes map[string]Handler)
      args:
        - "!tagged:handler"
```

- The generator compares the underlying type, so a named type is valid:
  `type Registry map[string]Handler`, or
  `type Routes func(yield func(string, Handler) bool)`. The callback of a
  sequence must be an unnamed function type: `iter.Seq2` does not convert to
  `func(Yield)` with a named `Yield`.
- The key type of a map or a sequence must be `string`. A named string type
  such as `type Route string` is a generation error.
- Any other parameter type is a generation error, also an interface such as
  `any`.
- `!spread:!tagged:name` accepts only the slice shape.
- A slice converts its elements: a tag of `*HandlerA` fills a `[]Handler`
  parameter. A map (the generated code calls `maps.Collect`) and a sequence do
  not convert. Their element type must be identical to the element type of the
  tag.
- The container builds all services of the collection before the constructor
  of the consumer runs. A sequence does not build services when you iterate
  it, and you can iterate it more than one time.

The order of a slice and of a sequence comes from [sorting](#tag-sorting). A
map has no order, so use a sequence when the consumer needs one.

## Keys

The map and the sequence give each service a key:

- The tag attribute `id` is the key. This attribute name is reserved.
- When the tag entry has no `id`, the key is the ID of the service that
  declares the tag.

```yaml
services:
  users:
    constructor:
      func: "github.com/myapp.NewUsersHandler"
    tags:
      # key "/users"
      - { name: "handler", id: "/users" }

  orders:
    constructor:
      func: "github.com/myapp.NewOrdersHandler"
    tags:
      - "handler"  # key "orders"
```

**Rules:**
- The value of `id` must be a non-empty string. GenDI checks every tag entry,
  also when no consumer uses the keys
- Keys must be unique in a tag. GenDI checks this when a map or a sequence
  consumes the tag, or when the tag is public. A slice consumer does not see
  the keys, so a duplicate key does not stop it
- A service can declare the same tag more than one time. Each entry is one
  element of the collection, with its own key and its own `sort_by` value.
  Use this to register one service under two keys
- A [decorator](./decorators.md) does not change the key. The tags of the
  decorated service move to the outermost decorator, and the key of that
  decorator is the ID of the decorated service, as in Symfony
- An [autoconfigured](#auto-configuration) service has no tag attributes. Its
  key is its service ID, or the ID of the decorated service for the outermost
  decorator
- **This differs from Symfony.** In Symfony, the consumer names the key
  attribute with `index_by`, or a method of the service gives the key
  (`default_index_method`, `#[AsTaggedItem]`). In GenDI, the key attribute is
  always `id`, and a service cannot give its own key. `!tagged:` has no
  options, so the key belongs to the tag entry. The fallback is the same as in
  Symfony: the ID of the decorated service, then the service ID

## Tag Sorting

When `sort_by` is specified, services are sorted by the tag attribute:

```yaml
tags:
  middleware:
    element_type: "github.com/myapp.Middleware"
    sort_by: "order"  # Sort by "order" attribute

services:
  auth:
    tags:
      - { name: "middleware", order: 10 }

  logging:
    tags:
      - { name: "middleware", order: 1 }

  metrics:
    tags:
      - { name: "middleware", order: 5 }
```

Result: `[auth, metrics, logging]` — descending by the attribute, higher value
first.

The attribute value must be an integer: an integer scalar, a float without a
fraction, or a decimal string. A service whose tag omits the attribute sorts as
`0`. Any other value is a generation error, for example `"first"`, `1.5`,
`true`, or `null`. Services with equal values are ordered by service ID. Without `sort_by`, the collection is ordered by service ID.
Two entries of one service are ordered by their [keys](#keys).
`sort_by: id` is a generation error: the key is a string, not an integer.

## Public Tag Getters

```yaml
tags:
  handler:
    element_type: "github.com/myapp.Handler"
    public: true
```

Generated methods, for a tag whose element type is `app.Handler`:
```go
func (c *Container) GetTaggedWithHandler() (iter.Seq2[string, app.Handler], error)
func (c *Container) MustTaggedWithHandler() iter.Seq2[string, app.Handler]
```

The getter returns pairs of [key](#keys) and service, in collection order.
`for _, h := range seq` reads the services as it reads a slice. For a map, use
`maps.Collect(seq)`.

## Auto-Configuration

```yaml
tags:
  handler:
    element_type: "github.com/myapp.Handler"
    autoconfigure: true
```

Every service whose resolved type implements `Handler` — that is, is assignable
to it — is automatically tagged with `handler`. The constructor does not have to
return the interface itself; a concrete return type that satisfies it is enough.

**Rules:**
- Only a declared tag can autoconfigure; `element_type` is required and must
  be an interface type
- Cannot be combined with `sort_by`
- Services are tagged at IR build time, after decorator expansion, so a
  decorated service participates through its outermost decorator's type
- Aliases, decorator `.inner` services, and services with
  `autoconfigure: false` (set directly or through `_default`) are excluded
- An alias cannot set `autoconfigure`: the flag of its target applies. An
  explicit value on an alias is a configuration error
- Explicit tags are kept; autoconfigure only adds the services that are
  missing, and the resulting collection is ordered by service ID
- An autoconfigured collection may legitimately be empty

With the tag above and a decorated handler, only the decorator is
autoconfigured:

```yaml
services:
  base:
    constructor:
      func: "github.com/myapp.NewBaseHandler"

  decorated:
    decorates: "base"
    constructor:
      func: "github.com/myapp.NewDecoratedHandler"
      args:
        - "@.inner"
```

`decorated` is tagged if its type implements `Handler`; `base` — now an alias
to `decorated` — and the generated `decorated.inner` never participate.

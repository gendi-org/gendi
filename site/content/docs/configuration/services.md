---
title: Services
weight: 1
description: "Defining a service: the constructor, the optional type contract, and every field a service entry accepts."
---

Services are objects constructed and managed by the container.

## Service Definition

```yaml
services:
  service_id:
    # Service aliasing
    alias: "other_service"  # Alias to another service
    # Decoration
    decorates: "base_service"  # Decorate another service
    decoration_priority: 10  # Higher priority is the outer decorator
    # Optional: Explicit type (inferred from constructor if omitted)
    type: "github.com/myapp.Service"
    # Constructor configuration
    constructor:
      # Function constructor
      func: "github.com/myapp.NewService"
      # OR method constructor
      method: "@other_service.CreateService"
      # Constructor arguments
      args:
        - "@dependency"  # Service reference
        - "%parameter%"  # Parameter reference
        - "!tagged:tag.name"  # Tagged services
        - "@.inner"  # Inner service (decorators only)
        - "literal string"  # Literal value
        - 123  # Literal number
        - true  # Literal bool
    # Lifecycle (default: shared=true)
    shared: true  # Singleton (cached)
    # shared: false creates new instance each time

    # Public API exposure
    public: true  # Generate public getter method
    # Participation in autoconfigured tags (default: true; not on an alias)
    autoconfigure: true
    # Tagging (not on an alias: tag the target service instead)
    tags:
      - "tag.name"  # String shorthand, no attributes
      - { name: "tag.name", attribute1: "value1", priority: 100 }  # Every field except 'name' is an attribute
```

A service ID must not end with `.inner` — that suffix is reserved for
decorator expansion.

## Constructor arguments

Use a YAML sequence for `constructor.args`, even for one [argument](./arguments.md).
GenDI reads `args: ["hello"]` and `args: !!seq ["hello"]` the same way.
For a call with no arguments, omit `args` or use `args: []`.

## Type Names in the Generated Code

The output package must be able to name each type that the generated code
contains:

- the return type of a constructor;
- the type arguments of a generic constructor;
- the defined type of a parameter that gets a `%param%` value;
- the element type of a slice that GenDI converts.

If a package boundary hides an alias, GenDI uses the type that the alias
names. GenDI checks these names only for [reachable services](./visibility.md#reachability).
For a tagged service, GenDI can use an
[alias from the tag](./tags.md#declared-and-implicit-tags) for the same type.

## The `type` Field

`type` is optional. When omitted, the service type is the constructor's
return type. When present it is a contract: the inferred constructor type
must match it, or generation fails. It is not a conversion — declaring a
supertype does not widen the service.

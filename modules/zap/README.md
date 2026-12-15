# zap

Compiler passes for [go.uber.org/zap](https://pkg.go.dev/go.uber.org/zap).

The package does not import zap, so it adds no dependency to the module of
GenDI. The project that registers a pass has zap in its own `go.mod`.

## NewNamedLoggerPass

**Pass name:** `zap`

Gives each service its own named logger. For every service with a `logger` tag
and a `channel` attribute, the pass:

1. adds a non-shared service `<service id>.logger` built from
   `method: "@logger.Named"` with the argument `"<channel>"`;
2. replaces the `@logger` arguments of that service with the new
   `<service id>.logger`.

The receiver is the service ID `logger` literally, so the config must define a
service `logger` of type `*zap.Logger`. Services without a `logger` tag, or whose
tag has no `channel` attribute, do not change. A `channel` that is not a string,
or a service `<service id>.logger` that the config already has, stops the
generation with an error at the `logger` tag.

```yaml
services:
  logger:
    constructor:
      func: "go.uber.org/zap.NewProduction"

  repository:
    constructor:
      func: "github.com/myapp/repo.New"
      args:
        - "@logger"  # becomes @repository.logger
    tags:
      - { name: "logger", channel: "database" }
```

Register the pass in the generator of the project:

```go
package main

import (
    "flag"

    di "github.com/gendi-org/gendi"
    "github.com/gendi-org/gendi/cmd"
    "github.com/gendi-org/gendi/modules/zap"
)

func main() {
    cmd.MustRun(flag.CommandLine, []di.Pass{zap.NewNamedLoggerPass()}, cmd.BuiltinSelectablePasses())
}
```

### Migrate from a copy of the pass

A project with its own copy of this pass (often `zapx.NamedLoggerPass`)
replaces the copy with `zap.NewNamedLoggerPass()` in the generator. The tag
`logger` in the configs does not change.

The pass then also checks for a declared `<service id>.logger` and for a
`channel` that is not a string. The copy replaced such a service silently and
ignored such a channel.

A project that needs other names, for example a different service ID than
`logger`, configures `di.ScopedDependencyPass` itself. See
[Compiler Passes](../../site/content/docs/passes.md#giving-each-service-its-own-variant-of-a-dependency).

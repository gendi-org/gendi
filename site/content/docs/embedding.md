---
title: Building a Custom Generator
weight: 7
description: "The generator of your own project: a small main package around cmd.MustRun, recorded as a go tool, where your compiler passes run with the flags and diagnostics of the stock one."
---

Passes only run inside a generator binary that registers them. GenDI
recommends a generator of your own in every project, built around `cmd.Run` or
`cmd.MustRun`. [Getting Started](_index.md) starts with one. When you add a
pass later, you change one file and keep the same commands. The stock `gendi`
command is this generator without passes of your own.

## Building a Custom Generator

### 1. Create Generator Package

**tools/gendi/main.go:**
```go
package main

import (
    "flag"

    di "github.com/gendi-org/gendi"
    "github.com/gendi-org/gendi/cmd"
    "github.com/gendi-org/gendi/modules/zap"
    "github.com/myapp/internal/passes"
)

func main() {
    // Passes that always run
    always := []di.Pass{
        zap.NewNamedLoggerPass(),
        &passes.AutoTagPass{},
    }

    // Passes that run only with --enable-pass
    selectablePasses := append(cmd.BuiltinSelectablePasses(), &passes.ValidationPass{})

    cmd.MustRun(flag.CommandLine, always, selectablePasses)
}
```

### 2. Record It as a Tool

```bash
go get -tool ./tools/gendi
```

The command adds the line `tool <module>/tools/gendi` to `go.mod`, and GenDI as
a dependency. After it, `go tool gendi` builds and runs your generator:

```bash
# AutoTagPass always runs
go tool gendi --config=gendi.yaml --out=./di --pkg=di

# Enable ValidationPass via flag
go tool gendi --config=gendi.yaml --out=./di --pkg=di --enable-pass=validation
```

The go command keeps the binary in its build cache, and rebuilds it when the
code of a pass changes. Do not give the generator its own `go.mod`. GenDI finds
the modules of your configs through the `go.mod` of the module that holds
them, and the requirements of the generator must be in the same file.

### 3. Integrate with go:generate

```go
//go:generate go tool gendi --config=gendi.yaml --out=./di --pkg=di
```

### 4. Format Configs

A generator built around `cmd.Run` or `cmd.MustRun` also has the `fmt`
subcommand of the stock binary. You do not change `main.go` for it:

```bash
# List the configs whose layout differs from the canonical layout
go tool gendi fmt -l $(git ls-files '*gendi.yaml')

# Format them in place
go tool gendi fmt -w $(git ls-files '*gendi.yaml')
```

The flags and the canonical layout are on the [CLI page](cli.md#format-configs).
A generator that does not call `cmd.Run` can call `cmd.Format` itself.

## CLI Passes

Custom generator binaries built with `cmd.Run` or `cmd.MustRun` register two types of passes:

- **Always-included passes**: Passed as the first `passes` parameter, always run
- **Selectable passes**: Passed as the second `selectablePasses` parameter, filtered by `--enable-pass` flag

Pass names come from `Name()`. If the same pass name is registered more than once, only the first included pass runs.

`cmd.BuiltinSelectablePasses()` returns the set the stock `gendi` binary
registers — `di.ExposeAllPass` (`expose-all`); include it in your own
selectable list to keep it available:

```go
selectablePasses := append(cmd.BuiltinSelectablePasses(), &passes.ValidationPass{})
```

`cmd.Run` validates pass flags before generation and returns an error if a name passed to `--enable-pass` does not match any registered selectable pass.

Use `di.Pass` when calling `di.ApplyPasses`, `cmd.Generate`, `cmd.Run`, or `cmd.MustRun`.

## Complete Example

See [gendi-example-app](https://github.com/gendi-org/gendi-example-app) (`tools/gendi/`) for a production-ready implementation featuring:

### Custom Pass: Channel Logger

Automatically adds structured logging with channel names to method constructors:

```go
type ChannelLoggerPass struct{}

func (p *ChannelLoggerPass) Name() string {
    return "channel-logger"
}

func (p *ChannelLoggerPass) Process(cfg *di.Config) (*di.Config, error) {
    for id, svc := range cfg.Services {
        // Only process method constructors
        if svc.Constructor.Method == "" {
            continue
        }

        // Extract service name from ID (e.g., "log.database" → "database")
        parts := strings.Split(id, ".")
        if len(parts) < 2 {
            continue
        }
        channel := parts[len(parts)-1]

        // Add channel and channel name as variadic arguments
        svc.Constructor.Args = append(
            svc.Constructor.Args,
            di.Argument{
                Kind:  di.ArgLiteral,
                Literal: di.NewStringLiteral("channel"),
            },
            di.Argument{
                Kind:  di.ArgLiteral,
                Literal: di.NewStringLiteral(channel),
            },
        )

        cfg.Services[id] = svc
    }

    return cfg, nil
}
```

### Running the Example

Clone [gendi-example-app](https://github.com/gendi-org/gendi-example-app), then:

```bash
# Run custom generator
go run ./tools/gendi --config=./cmd/gendi.yaml --out=./cmd --pkg=main

# Run the application
go run ./cmd
```

### Example Output

```
Config before pass:
  Services: 2
  log.database: method constructor with 0 args
  log.auth: method constructor with 0 args

Config after pass:
  Services: 2
  log.database: method constructor with 2 args
  log.auth: method constructor with 2 args

Generated container with 2 services
```

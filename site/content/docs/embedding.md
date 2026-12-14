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

[gendi-example-app](https://github.com/gendi-org/gendi-example-app) is a real
service that uses one generator of its own for two containers:

- [`tools/gendi/main.go`](https://github.com/gendi-org/gendi-example-app/blob/master/tools/gendi/main.go)
  registers `stdlib.NewSLogPass()` as a pass that always runs, and `expose-all` as a
  selectable pass.
- The config of each domain package gives its services a logger with a
  channel. See the `logger` tag in
  [`internal/user/gendi.yaml`](https://github.com/gendi-org/gendi-example-app/blob/master/internal/user/gendi.yaml).
  The pass replaces `@logger` in these services with a logger for the
  channel.
- [`cmd/api/main.go`](https://github.com/gendi-org/gendi-example-app/blob/master/cmd/api/main.go)
  generates the container of the application from
  [`cmd/api/gendi.yaml`](https://github.com/gendi-org/gendi-example-app/blob/master/cmd/api/gendi.yaml).
  Only this config marks services public, with aliases for the services that
  the application uses. The domain configs mark nothing public.
- [`test/integration/di/gen.go`](https://github.com/gendi-org/gendi-example-app/blob/master/test/integration/di/gen.go)
  generates a container for the integration tests from the same configs, with
  `--enable-pass=expose-all`. The tests get a getter for each service, and the
  container of the application does not change.

To run it, follow the README of the repository: it starts PostgreSQL in Docker,
then runs `make generate && make run`.

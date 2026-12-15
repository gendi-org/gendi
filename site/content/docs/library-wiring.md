---
title: Shipping Wiring in a Library
weight: 4
description: "Publishing a gendi.yaml from your own library so consumers import it by module path, without your API or dependency graph knowing about it."
---

A library that wants to be easy to wire usually settles for exposing
constructors and a paragraph of README explaining the order to call them in.
The alternative most DI frameworks offer is worse: publish a module object, and
now every consumer of the library depends on the framework, whether they use it
or not.

GenDI lets a library ship its wiring as a file. The library's Go API keeps no
trace of it, its dependency graph does not grow, and a consumer who never runs
GenDI is unaffected.

## The library side

A config sits next to the code it wires:

```
greetlib/
├── go.mod
├── greet.go
└── gendi.yaml
```

Nothing is added to `go.mod` — the wiring is data, not a dependency:

```
module example.com/greetlib
```

```yaml
# gendi.yaml
parameters:
  greetlib.greeting: "Hello"

services:
  greetlib.greeter:
    constructor:
      func: "$this.New"
      args:
        - "%greetlib.greeting%"
```

`$this` is the Go package path of the directory the config lives in, so the
file keeps working whoever imports it and wherever the module is checked out.

## The consumer side

Depend on the library the ordinary way, then import its config by module path:

```yaml
# gendi.yaml
imports:
  - "example.com/greetlib/gendi.yaml"

parameters:
  greetlib.greeting: "Hola"

services:
  greeter:
    alias: "greetlib.greeter"
    public: true
```

The module is located through the consumer's `go.mod` graph, `replace`
directives included. See [Imports](configuration/imports.md) for the resolution
rules and the sandboxing that goes with them.

Generating produces a container that calls the library directly:

```go
var DefaultContainerParameters = parameters.NewProviderMap(map[string]any{
	"greetlib.greeting": "Hola",
})
```

```go
func (c *Container) buildGreetlibGreeter() (*greetlib.Greeter, error) {
	var zero *greetlib.Greeter
	param0_greetlib_greeting, err := c.paramsResolver.String("greetlib.greeting")
	if err != nil {
		return zero, fmt.Errorf("service %q arg[%d] param %q: %w", "greetlib.greeter", 0, "greetlib.greeting", err)
	}
	return greetlib.New(param0_greetlib_greeting), nil
}
```

```
Hola, world!
```

Two things to notice. The consumer's `greetlib.greeting` replaced the library's
default — a library's parameters are defaults, and the importing file is merged
last. And the generated code imports `example.com/greetlib` and calls its
constructor: nothing about the wiring survives into the running program.

## Conventions

### Namespace every ID and parameter

Service IDs and parameter names share one flat space across every imported
file, and later definitions win silently. Prefix both with the library name —
`greetlib.greeter`, `greetlib.greeting` — the way
[`stdlib/gendi.yaml`](https://github.com/gendi-org/gendi/blob/master/stdlib/gendi.yaml)
does with `stdlib.`. Without a prefix, two libraries that both declare `logger`
will quietly overwrite each other in whichever order they were imported.

### Do not mark anything public

Visibility is the application's decision. `public: true` is also a pruning
root, so a public service in a library is emitted into *every* consumer's
container and can never be pruned away:

```go
func (c *Container) GetGreetlibShouty() (*greetlib.Greeter, error)
func (c *Container) MustGreetlibShouty() *greetlib.Greeter
```

Leave the services internal and let the consumer alias the ones it wants, as
above. See [Aliases and Visibility](configuration/visibility.md).

### Use explicit package paths outside the config's own directory

`$this` follows the directory of the file it appears in, not the module root.
Splitting a library config into `services/*.yaml` and writing `$this.New` there
makes GenDI look for a Go package that does not exist:

```
generate: -: no required module provides package example.com/greetlib/services; to add it:
	go get example.com/greetlib/services
```

In a split config, write the package path out in full — which is what
`stdlib/gendi.yaml` does.

### What the consumer needs

- the library as a normal module dependency, so the import resolves through
  `go.mod`. If no package of the consumer imports a package of the library,
  see [A module with only wiring](#a-module-with-only-wiring)
- the `github.com/gendi-org/gendi` module itself, if any config in the graph
  declares a tag — see
  [Troubleshooting](troubleshooting.md#no-required-module-provides-package-githubcomgendi-orggendistdlib)

## A module with only wiring

The wiring can live apart from the code that it calls. For example, a module of
your organization holds a `gendi.yaml` for zap, and every service of your
organization imports it, so that nobody copies the same file. The module has no
code that the container calls:

```
zapwiring/
├── go.mod
├── doc.go
└── gendi.yaml
```

```yaml
# gendi.yaml
services:
  zapwiring.logger:
    constructor:
      func: "go.uber.org/zap.NewProduction"
```

```yaml
# the gendi.yaml of the consumer
imports:
  - "example.com/zapwiring/gendi.yaml"

services:
  logger:
    alias: "zapwiring.logger"
    public: true
```

The generated container calls zap, not the module. If no package of the
consumer imports a package of the module, `go mod tidy` removes the module from
`go.mod`, and the next generation fails:

```
/path/to/myapp/gendi.yaml:2:5: load config: resolve import "example.com/zapwiring/gendi.yaml": no module required by /path/to/myapp/go.mod provides it; to add it:
	go get example.com/zapwiring
1 | imports:
2 |   - example.com/zapwiring/gendi.yaml
        ^
3 | 
4 | services:
5 |   logger:
6 |     alias: "zapwiring.logger"
```

Two things keep the module in `go.mod`:

1. The module has a Go package in the directory of its `gendi.yaml`. A
   `doc.go` with only a package clause is sufficient:

   ```go
   // Package zapwiring holds only the gendi.yaml that wires zap.
   package zapwiring
   ```

2. The generator of the consumer imports this package:

   ```go
   package main

   import (
       "flag"

       "github.com/gendi-org/gendi/cmd"

       // The module holds only a gendi.yaml. The import keeps it in go.mod.
       _ "example.com/zapwiring"
   )

   func main() {
       cmd.MustRun(flag.CommandLine, nil, cmd.BuiltinSelectablePasses())
   }
   ```

Only the generator links the package. The program that uses the container does
not import it. A module that also holds compiler passes needs no blank import:
the generator imports it to register the passes, as with
[modules/zap](https://github.com/gendi-org/gendi/blob/master/modules/zap/README.md).

The same applies to a library that wires its own code: if pruning removes all
of its services from the container, no package imports the library any more.

## What this is not

It is not a plugin mechanism. The config is read at generation time by the
consumer's own run of GenDI; the library never executes and never registers
anything. That is the point: the file is inert until someone chooses to
generate against it.

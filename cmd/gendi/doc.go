// Command gendi generates a dependency injection container in Go from a YAML
// configuration.
//
// It is the stock generator: the built-in passes of GenDI and nothing else.
// A project copies its main.go to tools/gendi/main.go, records it with
// "go get -tool ./tools/gendi" and later adds its own passes there. The
// Getting Started page shows this file, and a test keeps the two equal.
//
// To try GenDI without a generator of your own:
//
//	go run github.com/gendi-org/gendi/cmd/gendi@latest --config=gendi.yaml --out=./di --pkg=di
//
// The flags are documented at https://gendi.dev/docs/cli/
package main

package ir

import (
	"testing"

	di "github.com/gendi-org/gendi"
	"github.com/gendi-org/gendi/typeres"
)

func TestBuilderScopesTagsToOneBuild(t *testing.T) {
	const app = "github.com/gendi-org/gendi/generator/testdata/app"
	resolver := typeres.NewResolver("..", "")
	if err := resolver.LoadPackages([]string{app, StdlibPkgPath}); err != nil {
		t.Fatal(err)
	}
	builder := NewBuilder(resolver, "example.com/di")
	consumer := func(name string, spread bool) di.Service {
		return di.Service{
			Constructor: di.Constructor{
				Func: app + "." + name,
				Args: []di.Argument{{Kind: di.ArgTagged, Value: "handler", Spread: spread}},
			},
			Public: true,
		}
	}

	var previous *Argument
	for _, tt := range []struct {
		name        string
		constructor string
		wantType    string
	}{
		{name: "concrete", constructor: "NewHandlerMap", wantType: "*" + app + ".HandlerA"},
		{name: "interface", constructor: "NewHandlerRegistry", wantType: app + ".Handler"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &di.Config{Services: map[string]di.Service{
				"item": {
					Constructor: di.Constructor{Func: app + ".NewHandlerA"},
					Tags:        []di.ServiceTag{{Name: "handler"}, {Name: "marker"}},
				},
				"server":   consumer("NewServer", true),
				"registry": consumer(tt.constructor, false),
			}}
			container, err := builder.Build(cfg)
			if err != nil {
				t.Fatal(err)
			}
			if len(container.tags) != 0 || container.Services[tagServicePrefix+"marker"] != nil {
				t.Fatal("the container retained a tag builder or built a marker collection")
			}
			item := container.Services["item"]
			registry := container.Services["registry"].Constructor.Args[0]
			server := container.Services["server"].Constructor.Args[0].Inner
			collection := container.Services[tagServicePrefix+"handler"]
			if collection == nil || registry.Service != collection || server.Service != collection {
				t.Fatal("the map and spread arguments must refer to the same collection")
			}
			if registry.Tag != item.Tags[0].Tag || server.Tag != registry.Tag || len(registry.Tag.Entries) != 1 {
				t.Fatal("the service and both arguments must share one tag with one entry")
			}
			if got := registry.Tag.ElementType.String(); got != tt.wantType {
				t.Fatalf("element type = %s, want %s", got, tt.wantType)
			}
			if previous != nil && (registry.Tag == previous.Tag || collection == previous.Service) {
				t.Fatal("two builds share a tag or collection")
			}
			previous = registry
		})
	}
}

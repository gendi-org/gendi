package ir

import (
	"errors"
	"go/token"
	"go/types"
	"testing"

	di "github.com/gendi-org/gendi"
	"github.com/gendi-org/gendi/srcloc"
	"github.com/gendi-org/gendi/typeres"
)

func TestServiceRefResolverPhase(t *testing.T) {
	plain := types.NewSlice(types.Typ[types.String])
	first := types.NewNamed(types.NewTypeName(token.NoPos, nil, "First", nil), plain, nil)
	second := types.NewNamed(types.NewTypeName(token.NoPos, nil, "Second", nil), plain, nil)
	alias := types.NewAlias(types.NewTypeName(token.NoPos, nil, "Alias", nil), first)
	private := types.NewNamed(types.NewTypeName(token.NoPos, nil, "private", nil), plain, nil)
	boxed := types.NewSlice(types.Universe.Lookup("any").Type())
	ints := types.NewSlice(types.Typ[types.Int])
	output := types.NewPackage("example.com/di", "di")
	local := types.NewNamed(types.NewTypeName(token.NoPos, output, "c", nil), boxed, nil)

	for _, tt := range []struct {
		name         string
		from, to     types.Type
		spread       bool
		target       types.Type
		copyElements bool
		wantErr      bool
	}{
		{name: "same type", from: first, to: first},
		{name: "alias", from: alias, to: first},
		{name: "plain source", from: plain, to: first},
		{name: "plain target", from: first, to: plain},
		{name: "distinct types", from: first, to: second, target: second},
		{name: "alias of a distinct type", from: alias, to: second, target: second},
		{name: "private target", from: first, to: private, target: plain},
		{name: "local target with receiver name", from: ints, to: local, target: boxed, copyElements: true},
		{name: "interface elements", from: first, to: boxed, target: boxed, copyElements: true},
		{name: "spread", from: first, to: boxed, spread: true, target: boxed, copyElements: true},
		{name: "incompatible elements", from: first, to: ints, wantErr: true},
		{name: "incompatible spread", from: first, to: ints, spread: true, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			loc := srcloc.NewLocation("services.yaml", 8, 11)
			cfg := di.NewConfig()
			cfg.Services["result"] = di.Service{Constructor: di.Constructor{Args: []di.Argument{{SourceLoc: loc}}}}
			container := NewContainer()
			source := &Service{ID: "source", Type: tt.from}
			container.Services[source.ID] = source
			ref := &Argument{Kind: ServiceRefArg, Service: source, Type: tt.to}
			arg := ref
			if tt.spread {
				arg = &Argument{Kind: SpreadArg, Inner: ref, Type: tt.to}
			}
			container.Services["result"] = &Service{ID: "result", Constructor: &Constructor{Args: []*Argument{arg}}}

			err := (&serviceRefResolverPhase{outputPkg: typeres.OutputPackage(output.Path())}).Apply(cfg, container)
			if tt.wantErr {
				if e, ok := errors.AsType[*srcloc.Error](err); !ok || e.Loc != loc {
					t.Fatalf("expected an error at %v, got %v", loc, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got := ref.Conversion
			if tt.target == nil {
				if got != nil {
					t.Fatalf("expected direct assignment, got %+v", got)
				}
				return
			}
			if got == nil || !types.Identical(got.Target, tt.target) || got.CopyElements != tt.copyElements {
				t.Fatalf("conversion = %+v, want target %s and CopyElements %t", got, tt.target, tt.copyElements)
			}
		})
	}
}

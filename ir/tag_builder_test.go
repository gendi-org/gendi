package ir

import (
	"errors"
	"go/token"
	"go/types"
	"strings"
	"testing"

	"github.com/gendi-org/gendi/srcloc"
)

func TestTagBuilderInferElementType(t *testing.T) {
	pkg := types.NewPackage("example.com/app", "app")
	named := func(name string, underlying types.Type) types.Type {
		return types.NewNamed(types.NewTypeName(token.NoPos, pkg, name, nil), underlying, nil)
	}
	port := func(name string, methods ...string) types.Type {
		var funcs []*types.Func
		for _, method := range methods {
			funcs = append(funcs, makeFunc(pkg, method, nil, types.Typ[types.Int]))
		}
		return named(name, types.NewInterfaceType(funcs, nil).Complete())
	}
	reader := port("Reader", "Read")
	writer := port("Writer", "Write")
	both := port("ReadWriter", "Read", "Write")
	otherReader := port("OtherReader", "Read")
	firstAlias := types.NewAlias(types.NewTypeName(token.NoPos, pkg, "First", nil), reader)
	secondAlias := types.NewAlias(types.NewTypeName(token.NoPos, pkg, "Second", nil), reader)
	hidden := named("hidden", types.NewInterfaceType(nil, nil).Complete())
	publicAlias := types.NewAlias(types.NewTypeName(token.NoPos, pkg, "Public", nil), hidden)
	empty := types.NewInterfaceType(nil, nil).Complete()
	number := types.Typ[types.Int]
	slice := types.NewSlice(number)
	text := types.NewAlias(types.NewTypeName(token.NoPos, pkg, "text", nil), types.Typ[types.String])
	texts := types.NewSlice(types.Typ[types.String])
	list := named("List", slice)
	values := named("Values", slice)

	for _, tt := range []struct {
		name     string
		elements []types.Type
		service  types.Type
		want     types.Type
	}{
		{name: "interface first", elements: []types.Type{empty, number}, want: number},
		{name: "concrete first", elements: []types.Type{number, empty}, want: number},
		{name: "last type satisfies both interfaces", elements: []types.Type{reader, writer, both}, want: both},
		{name: "no consumer supplies a common type", elements: []types.Type{reader, writer}, service: both},
		{name: "equal method sets", elements: []types.Type{reader, otherReader}, want: otherReader},
		{name: "equal method sets in reverse order", elements: []types.Type{otherReader, reader}, want: otherReader},
		{name: "nested private alias", elements: []types.Type{types.NewSlice(text), texts}, want: texts},
		{name: "nested private alias in reverse order", elements: []types.Type{texts, types.NewSlice(text)}, want: texts},
		{name: "public aliases", elements: []types.Type{secondAlias, firstAlias}, want: firstAlias},
		{name: "public aliases in reverse order", elements: []types.Type{firstAlias, secondAlias}, want: firstAlias},
		{name: "public alias of a private type", elements: []types.Type{hidden, publicAlias}, want: publicAlias},
		{name: "public alias of a private type in reverse order", elements: []types.Type{publicAlias, hidden}, want: publicAlias},
		{name: "services have the unnamed slice", elements: []types.Type{slice, list, empty}, service: slice, want: slice},
		{name: "services have the unnamed slice in reverse order", elements: []types.Type{empty, list, slice}, service: slice, want: slice},
		{name: "services have the defined slice", elements: []types.Type{list, slice, empty}, service: list, want: list},
		{name: "services have the defined slice in reverse order", elements: []types.Type{empty, slice, list}, service: list, want: list},
		{name: "only the unnamed slice accepts the service", elements: []types.Type{list, slice}, service: values, want: slice},
	} {
		t.Run(tt.name, func(t *testing.T) {
			builder := newTagBuilder("test")
			loc := srcloc.NewLocation("test.yaml", 3, 5)
			for i, elem := range tt.elements {
				_, err := builder.addConsumer(tagConsumer{
					serviceID: "svc", index: i, loc: loc,
					arg:  &Argument{Kind: TaggedArg, Type: types.NewSlice(elem), TagShape: TagShapeSlice},
					elem: elem,
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			if tt.service != nil {
				builder.addEntry(&ServiceTag{Service: &Service{ID: "item", Type: tt.service}})
			}
			err := builder.resolveElementType(builder.candidates("example.com/di"))
			if tt.want == nil {
				src, ok := errors.AsType[*srcloc.Error](err)
				if !ok || src.Loc != loc || !strings.Contains(src.Message, "cannot infer element_type") {
					t.Fatalf("expected an inference error at %s, got %v", loc, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := builder.tag.ElementType; !types.Identical(got, tt.want) || got.String() != tt.want.String() {
				t.Errorf("element type = %v, want %v", builder.tag.ElementType, tt.want)
			}
		})
	}
}

package typeres

import (
	"go/token"
	"go/types"
	"testing"
)

func TestOutputPackageVisibleType(t *testing.T) {
	pkg := types.NewPackage("example.com/app", "app")
	ext := types.NewPackage("example.com/ext", "ext")
	name := func(pkg *types.Package, id string) *types.TypeName {
		return types.NewTypeName(token.NoPos, pkg, id, nil)
	}
	item := types.NewNamed(name(pkg, "Item"), types.NewStruct(nil, nil), nil)
	private := types.NewAlias(name(pkg, "hiddenItem"), item)
	receiver := types.NewAlias(name(pkg, "c"), types.Typ[types.Int])
	hidden := types.NewNamed(name(ext, "hidden"), types.NewInterfaceType(nil, nil).Complete(), nil)
	public := types.NewAlias(name(ext, "Public"), hidden)
	local := types.NewAlias(name(pkg, "local"), public)

	box := types.NewNamed(name(pkg, "Box"), types.NewStruct(nil, nil), nil)
	box.SetTypeParams([]*types.TypeParam{
		types.NewTypeParam(name(pkg, "T"), types.Universe.Lookup("any").Type()),
	})
	boxOf := func(elem types.Type) types.Type {
		typ, err := types.Instantiate(nil, box, []types.Type{elem}, true)
		if err != nil {
			t.Fatal(err)
		}
		return typ
	}
	field := func(id string, typ types.Type) types.Type {
		f := types.NewField(token.NoPos, pkg, id, typ, true)
		return types.NewStruct([]*types.Var{f}, nil)
	}
	localField := field("hiddenItem", private)
	embeddedBox := func(elem types.Type) types.Type {
		return field("Box", types.NewPointer(boxOf(elem)))
	}
	nested := func(key, elem types.Type) types.Type {
		return types.NewMap(key, types.NewSlice(types.NewArray(types.NewChan(types.RecvOnly, types.NewPointer(elem)), 2)))
	}
	callback := func(elem types.Type) types.Type {
		param := types.NewParam(token.NoPos, pkg, "", elem)
		rest := types.NewParam(token.NoPos, pkg, "", types.NewSlice(elem))
		return types.NewSignatureType(nil, nil, nil, types.NewTuple(param, rest), types.NewTuple(param), true)
	}
	method := types.NewFunc(token.NoPos, ext, "handle", types.NewSignatureType(nil, nil, nil, nil, nil, false))
	sealed := types.NewInterfaceType([]*types.Func{method}, nil).Complete()
	api := types.NewNamed(name(ext, "API"), sealed, nil)
	embedded := types.NewInterfaceType(nil, []types.Type{api}).Complete()

	for _, tt := range []struct {
		name        string
		path        string
		input, want types.Type
	}{
		{name: "local alias", path: pkg.Path(), input: local, want: public},
		{name: "receiver name", path: pkg.Path(), input: receiver, want: types.Typ[types.Int]},
		{name: "local embedded alias", path: pkg.Path(), input: localField, want: localField},
		{name: "private embedded field", input: localField},
		{name: "embedded generic pointer", input: embeddedBox(private), want: embeddedBox(item)},
		{name: "exported alias", path: "example.com/di", input: local, want: public},
		{name: "inferred pointer", input: types.NewPointer(private), want: types.NewPointer(item)},
		{name: "map key and nested value", input: nested(private, local), want: nested(item, public)},
		{name: "generic argument", input: boxOf(private), want: boxOf(item)},
		{name: "variadic function", input: callback(private), want: callback(item)},
		{name: "private parameter", input: callback(hidden)},
		{name: "private method", input: sealed},
		{name: "local method", path: ext.Path(), input: sealed, want: sealed},
		{name: "embedded interface", input: embedded, want: embedded},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := OutputPackage(tt.path).VisibleType(tt.input)
			if got == nil || tt.want == nil {
				if got != tt.want {
					t.Errorf("VisibleType(%s, %q) = %v, want %v", tt.input, tt.path, got, tt.want)
				}
				return
			}
			if !types.Identical(got, tt.input) || got.String() != tt.want.String() {
				t.Errorf("VisibleType(%s, %q) = %s, want %s", tt.input, tt.path, got, tt.want)
			}
		})
	}
}

func TestOutputPackageInternalAlias(t *testing.T) {
	const root = "example.com/lib"
	for _, tt := range []struct {
		name, path, output string
		keep               bool
	}{
		{"owner", root + "/internal/impl", root, true},
		{"child", root + "/internal/impl", root + "/di", true},
		{"sibling", root + "/internal/impl", "example.com/di", false},
		{"shared prefix", root + "/internal", root + "2", false},
		{"nested", root + "/internal/sub/internal/impl", root + "/di", false},
		{"other directory", root + "/internalapi", "example.com/di", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pkg := types.NewPackage(tt.path, "impl")
			alias := types.NewAlias(types.NewTypeName(token.NoPos, pkg, "Name", nil), types.Typ[types.String])
			want := alias.Rhs()
			if tt.keep {
				want = alias
			}
			if got := OutputPackage(tt.output).VisibleType(alias); got != want {
				t.Errorf("VisibleType(%s, %q) = %v, want %v", alias, tt.output, got, want)
			}
		})
	}
}

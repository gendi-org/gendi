package generator

import (
	"go/token"
	"go/types"
	"testing"

	"github.com/gendi-org/gendi/ir"
)

type stubInliner struct {
	ok    bool
	value string
}

func (s stubInliner) TryInline(constructorDef, []string) (bool, string) {
	return s.ok, s.value
}

func newFunc(pkgPath, pkgName, name string) *types.Func {
	pkg := types.NewPackage(pkgPath, pkgName)
	sig := types.NewSignatureType(nil, nil, nil, types.NewTuple(), types.NewTuple(), false)
	return types.NewFunc(token.NoPos, pkg, name, sig)
}

func TestInlinerMakeSlice_Arguments(t *testing.T) {
	imports := NewImportManager("example.com/output")
	inliner := NewInlinerMakeSlice(imports)
	tests := []struct {
		name    string
		argDefs []*ir.Argument
		args    []string
		want    string
	}{
		{name: "no arguments", want: "[]int{}"},
		{
			name:    "one value",
			argDefs: []*ir.Argument{{Kind: ir.ServiceRefArg}},
			args:    []string{"a"},
			want:    "[]int{a}",
		},
		{
			name:    "two values",
			argDefs: []*ir.Argument{{Kind: ir.ServiceRefArg}, {Kind: ir.ServiceRefArg}},
			args:    []string{"a", "b"},
			want:    "[]int{a, b}",
		},
		{
			name:    "spread",
			argDefs: []*ir.Argument{{Kind: ir.SpreadArg}},
			args:    []string{"values..."},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cons := constructorDef{
				kind:    "func",
				funcObj: newFunc(ir.StdlibPkgPath, "stdlib", "MakeSlice"),
				result:  types.NewSlice(types.Typ[types.Int]),
				argDefs: tt.argDefs,
			}
			ok, call := inliner.TryInline(cons, tt.args)
			if ok != (tt.want != "") || call != tt.want {
				t.Fatalf("TryInline() = (%t, %q), want (%t, %q)", ok, call, tt.want != "", tt.want)
			}
		})
	}
}

func TestInlinerMakeSlice_NonStdlib(t *testing.T) {
	imports := NewImportManager("example.com/output")
	inliner := NewInlinerMakeSlice(imports)
	cons := constructorDef{
		kind:    "func",
		funcObj: newFunc("example.com/stdlib", "stdlib", "MakeSlice"),
		result:  types.NewSlice(types.Typ[types.Int]),
	}

	ok, _ := inliner.TryInline(cons, []string{"a"})
	if ok {
		t.Fatalf("expected inliner to skip non-stdlib MakeSlice")
	}
}

func TestInlinerComposite_Order(t *testing.T) {
	comp := NewInlinerComposite(
		stubInliner{ok: false, value: "nope"},
		stubInliner{ok: true, value: "first"},
		stubInliner{ok: true, value: "second"},
	)

	ok, call := comp.TryInline(constructorDef{}, []string{"a"})
	if !ok {
		t.Fatalf("expected composite to return a match")
	}
	if call != "first" {
		t.Fatalf("unexpected composite result: %s", call)
	}
}

func TestInlinerMakeChan_Inlines(t *testing.T) {
	imports := NewImportManager("example.com/output")
	inliner := NewInlinerMakeChan(imports)
	cons := constructorDef{
		kind:    "func",
		funcObj: newFunc("github.com/gendi-org/gendi/stdlib", "stdlib", "NewChan"),
		result:  types.NewChan(types.SendRecv, types.Typ[types.Int]),
	}

	ok, call := inliner.TryInline(cons, []string{"10"})
	if !ok {
		t.Fatalf("expected inliner to match NewChan")
	}
	if call != "make(chan int, 10)" {
		t.Fatalf("unexpected inlined call: %s", call)
	}
}

func TestInlinerMakeChan_WrongArgCount(t *testing.T) {
	imports := NewImportManager("example.com/output")
	inliner := NewInlinerMakeChan(imports)
	cons := constructorDef{
		kind:    "func",
		funcObj: newFunc("github.com/gendi-org/gendi/stdlib", "stdlib", "NewChan"),
		result:  types.NewChan(types.SendRecv, types.Typ[types.Int]),
	}

	ok, _ := inliner.TryInline(cons, nil)
	if ok {
		t.Fatalf("expected inliner to skip when size arg is missing")
	}
}

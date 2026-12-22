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

func TestConstructorTypeArgumentVisibility(t *testing.T) {
	impl := types.NewPackage("test/lib/internal/impl", "impl")
	integer := types.Typ[types.Int]
	tokenType := types.NewNamed(types.NewTypeName(token.NoPos, impl, "Token", nil), integer, nil)
	alias := types.NewAlias(types.NewTypeName(token.NoPos, impl, "ID", nil), integer)
	for _, tt := range []struct {
		name, output string
		arg, want    types.Type
	}{
		{"accessible", "test/lib", tokenType, tokenType},
		{"alias", "test/di", alias, integer},
		{"inaccessible", "test/di", tokenType, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			loc := srcloc.NewLocation("gendi.yaml", 4, 13)
			cfg := di.NewConfig()
			cfg.Services["size"] = di.Service{Constructor: di.Constructor{SourceLoc: loc}}
			cons := &Constructor{TypeArgs: []types.Type{tt.arg}, ResultType: integer}
			container := NewContainer()
			container.Services["size"] = &Service{ID: "size", Type: integer, Constructor: cons}

			phase := outputTypePhase{outputPkg: typeres.OutputPackage(tt.output)}
			err := phase.Apply(cfg, container)
			if tt.want == nil {
				src, ok := errors.AsType[*srcloc.Error](err)
				if !ok || src.Loc != loc || src.Message != `service "size" constructor.func: the output package cannot name type argument test/lib/internal/impl.Token` {
					t.Fatalf("expected a type argument error at %v, got %v", loc, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := cons.TypeArgs[0]; got != tt.want {
				t.Errorf("type argument = %v, want %v", got, tt.want)
			}
		})
	}
}

package generator

import (
	"bytes"
	"fmt"
	"go/types"
	"strconv"

	di "github.com/gendi-org/gendi"
	"github.com/gendi-org/gendi/internal/goliteral"
	"github.com/gendi-org/gendi/xmaps"
)

type ParametersRenderer struct {
	importManager *ImportManager
}

func NewParametersRenderer(importManager *ImportManager) *ParametersRenderer {
	return &ParametersRenderer{importManager: importManager}
}

func (r *ParametersRenderer) literalExpr(lit di.Literal) (string, error) {
	switch lit.Kind {
	case di.LiteralString:
		return strconv.Quote(lit.String()), nil
	case di.LiteralInt:
		// Explicitly int64: an untyped constant would become a platform
		// int inside map[string]any, breaking 32-bit builds for values
		// above MaxInt32 and diverging from the generation-time validation
		// representation.
		return fmt.Sprintf("int64(%d)", lit.Int()), nil
	case di.LiteralFloat:
		return goliteral.Float(lit.Float(), types.Typ[types.Float64]), nil
	case di.LiteralBool:
		return fmt.Sprintf("%t", lit.Bool()), nil
	default:
		return "", fmt.Errorf("unsupported literal kind %d", lit.Kind)
	}
}

func (r *ParametersRenderer) Render(params map[string]di.Parameter, containerName string, w *bytes.Buffer) error {
	if len(params) == 0 {
		return nil
	}

	r.importManager.ReserveImport(parametersPkgPath, "parameters")

	pkg := r.importManager.pkgAlias(parametersPkgPath, "parameters")
	fmt.Fprintf(w, "var %s = %s.NewProviderMap(map[string]any{\n", defaultParametersName(containerName), pkg)
	for _, name := range xmaps.OrderedKeys(params) {
		param := params[name]
		lit, err := r.literalExpr(param.Value)
		if err != nil {
			return fmt.Errorf("parameter %q: %w", name, err)
		}
		fmt.Fprintf(w, "\t%q: %s,\n", name, lit)
	}
	w.WriteString("})\n\n")

	return nil
}

package generator

import (
	"fmt"
	"go/types"
	"strconv"
	"strings"

	"github.com/gendi-org/gendi/internal/goliteral"
	"github.com/gendi-org/gendi/ir"
)

func literalValueExpr(lit ir.LiteralValue, target types.Type) (string, error) {
	switch lit.Type {
	case ir.StringLiteral:
		v, ok := lit.Value.(string)
		if !ok {
			return "", fmt.Errorf("string literal must be string")
		}
		return strconv.Quote(v), nil
	case ir.IntLiteral:
		v, ok := lit.Value.(int64)
		if !ok {
			return "", fmt.Errorf("int literal must be int64")
		}
		return fmt.Sprintf("%d", v), nil
	case ir.FloatLiteral:
		v, ok := lit.Value.(float64)
		if !ok {
			return "", fmt.Errorf("float literal must be float64")
		}
		return goliteral.Float(v, target), nil
	case ir.BoolLiteral:
		v, ok := lit.Value.(bool)
		if !ok {
			return "", fmt.Errorf("bool literal must be bool")
		}
		return fmt.Sprintf("%t", v), nil
	case ir.NullLiteral:
		return "nil", nil
	case ir.DurationLiteral:
		return "", fmt.Errorf("duration literals require conversion")
	case ir.StringsLiteral:
		v, ok := lit.Value.([]string)
		if !ok {
			return "", fmt.Errorf("strings literal must be []string")
		}
		quoted := make([]string, len(v))
		for i, item := range v {
			quoted[i] = strconv.Quote(item)
		}
		return "[]string{" + strings.Join(quoted, ", ") + "}", nil
	default:
		return "", fmt.Errorf("unsupported literal kind %d", lit.Type)
	}
}

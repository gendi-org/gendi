// Package goliteral formats Go literals for validation and code generation.
package goliteral

import (
	"go/types"
	"math"
	"strconv"
	"strings"
)

func Float(v float64, target types.Type) string {
	// The shortest decimal for a float64 can denote a different integer.
	// Keep fractional values intact so validation can reject them.
	if b, ok := target.Underlying().(*types.Basic); ok && b.Info()&types.IsInteger != 0 && v == math.Trunc(v) {
		return strconv.FormatFloat(v, 'f', 1, 64)
	}
	s := strconv.FormatFloat(v, 'g', -1, 64)
	if !strings.ContainsAny(s, ".e") {
		s += ".0"
	}
	return s
}

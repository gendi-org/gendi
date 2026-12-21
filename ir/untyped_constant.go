package ir

import (
	"fmt"
	"go/constant"
	"go/token"
	"go/types"
	"math"
	"math/big"
)

type untypedConstant struct {
	typ   types.Type
	value constant.Value
}

// describe preserves the value when a rounded decimal would hide the error.
func (c untypedConstant) describe() string {
	if v, ok := constant.Val(c.value).(*big.Rat); ok {
		if digits, exact := v.FloatPrec(); exact {
			return v.FloatString(digits)
		}
	}
	return c.value.ExactString()
}

func (c untypedConstant) integerFits(v constant.Value, basic *types.Basic, sizes types.Sizes) bool {
	bits := int(sizes.Sizeof(basic)) * 8
	if basic.Info()&types.IsUnsigned != 0 {
		return constant.Sign(v) >= 0 && constant.BitLen(v) <= bits
	}
	// The complement of a negative value must fit in the bits below the sign bit.
	if constant.Sign(v) < 0 {
		v = constant.UnaryOp(token.XOR, v, 0)
	}
	return constant.BitLen(v) < bits
}

// floatFits permits rounding if the result stays finite.
func (c untypedConstant) floatFits(v constant.Value, basic *types.Basic) bool {
	if basic.Kind() == types.Float32 || basic.Kind() == types.Complex64 {
		f, _ := constant.Float32Val(v)
		return !math.IsInf(float64(f), 0)
	}
	f, _ := constant.Float64Val(v)
	return !math.IsInf(f, 0)
}

// check uses the value as well as the type. AssignableTo alone cannot detect overflow.
func (c untypedConstant) check(target types.Type, sizes types.Sizes, describe func() string) error {
	if !types.AssignableTo(c.typ, target) {
		return fmt.Errorf("cannot use %s as %s", describe(), target)
	}
	if types.IsInterface(target) {
		// Go converts an untyped constant to its default type before assignment.
		target = types.Default(c.typ)
	}
	basic := target.Underlying().(*types.Basic)
	switch {
	case basic.Info()&types.IsInteger != 0:
		i := constant.ToInt(c.value)
		if i.Kind() != constant.Int {
			return fmt.Errorf("cannot represent %s as %s", describe(), target)
		}
		if !c.integerFits(i, basic, sizes) {
			return fmt.Errorf("%s overflows %s", describe(), target)
		}
	case basic.Info()&(types.IsFloat|types.IsComplex) != 0:
		im := constant.Imag(c.value)
		if basic.Info()&types.IsFloat != 0 && constant.Sign(im) != 0 {
			return fmt.Errorf("cannot represent %s as %s", describe(), target)
		}
		if !c.floatFits(constant.Real(c.value), basic) || !c.floatFits(im, basic) {
			return fmt.Errorf("%s overflows %s", describe(), target)
		}
	}
	return nil
}

package ir

import (
	"go/types"
	"slices"
)

func unwrapTypeArgs(t, origin types.Type, args *types.TypeList) types.Type {
	unwrapped := make([]types.Type, args.Len())
	for i := range unwrapped {
		unwrapped[i] = unwrapPrivateAliases(args.At(i))
	}
	if slices.Equal(unwrapped, slices.Collect(args.Types())) {
		return t
	}
	// The arguments retain their types. Without validation, Instantiate
	// always returns a nil error.
	instance, _ := types.Instantiate(nil, origin, unwrapped, false)
	return instance
}

// unwrapPrivateAliases replaces each private alias in t with its target. The
// generated code cannot name a private alias of another package.
func unwrapPrivateAliases(t types.Type) types.Type {
	switch v := t.(type) {
	case *types.Alias:
		if v.Obj().Pkg() != nil && !v.Obj().Exported() {
			return unwrapPrivateAliases(v.Rhs())
		}
		return unwrapTypeArgs(v, v.Origin(), v.TypeArgs())
	case *types.Named:
		return unwrapTypeArgs(v, v.Origin(), v.TypeArgs())
	case *types.Pointer:
		return types.NewPointer(unwrapPrivateAliases(v.Elem()))
	case *types.Slice:
		return types.NewSlice(unwrapPrivateAliases(v.Elem()))
	case *types.Array:
		return types.NewArray(unwrapPrivateAliases(v.Elem()), v.Len())
	case *types.Map:
		return types.NewMap(unwrapPrivateAliases(v.Key()), unwrapPrivateAliases(v.Elem()))
	case *types.Chan:
		return types.NewChan(v.Dir(), unwrapPrivateAliases(v.Elem()))
	}
	return t
}

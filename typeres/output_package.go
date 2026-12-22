package typeres

import (
	"go/types"
	"slices"
	"strings"
)

// OutputPackage is the import path of the package that contains the generated
// container. It determines which type names the container can use.
type OutputPackage string

func (p OutputPackage) canName(obj *types.TypeName) bool {
	pkg := obj.Pkg()
	if pkg == nil {
		return obj.Exported() || obj.Parent() == types.Universe
	}
	if pkg.Path() == string(p) {
		return true
	}
	if !obj.Exported() || pkg.Name() == "main" {
		return false
	}

	// The last internal directory sets the tightest import boundary.
	path := pkg.Path() + "/"
	if strings.HasPrefix(path, "internal/") {
		return false
	}
	if i := strings.LastIndex(path, "/internal/"); i >= 0 {
		return strings.HasPrefix(string(p)+"/", path[:i+1])
	}
	return true
}

func (p OutputPackage) instance(t, origin types.Type, args *types.TypeList) types.Type {
	var updated []types.Type
	for i := range args.Len() {
		arg := p.VisibleType(args.At(i))
		if arg == nil {
			return nil
		}
		if arg == args.At(i) {
			continue
		}
		if updated == nil {
			updated = slices.Collect(args.Types())
		}
		updated[i] = arg
	}
	if updated == nil {
		return t
	}
	// The arguments retain their types. Without validation, Instantiate
	// always returns a nil error.
	result, _ := types.Instantiate(nil, origin, updated, false)
	return result
}

func (p OutputPackage) tuple(t *types.Tuple) (*types.Tuple, bool) {
	var vars []*types.Var
	for i := range t.Len() {
		v := t.At(i)
		typ := p.VisibleType(v.Type())
		if typ == nil {
			return nil, false
		}
		if typ != v.Type() {
			if vars == nil {
				vars = slices.Collect(t.Variables())
			}
			vars[i] = types.NewParam(v.Pos(), v.Pkg(), v.Name(), typ)
		}
	}
	if vars == nil {
		return t, true
	}
	return types.NewTuple(vars...), true
}

func (p OutputPackage) signature(sig *types.Signature) *types.Signature {
	params, ok := p.tuple(sig.Params())
	if !ok {
		return nil
	}
	results, ok := p.tuple(sig.Results())
	if !ok {
		return nil
	}
	if params == sig.Params() && results == sig.Results() {
		return sig
	}
	return types.NewSignatureType(nil, nil, nil, params, results, sig.Variadic())
}

// A private field or method belongs to its package. The same spelling
// in another package creates a different type.
func (p OutputPackage) canDeclare(obj types.Object) bool {
	return obj.Exported() || obj.Pkg() == nil || obj.Pkg().Path() == string(p)
}

// An embedded type supplies the field name. Keep that name even when
// the type arguments need different aliases.
func (p OutputPackage) embeddedType(t types.Type) types.Type {
	switch v := t.(type) {
	case *types.Pointer:
		elem := p.embeddedType(v.Elem())
		if elem == nil {
			return nil
		}
		return types.NewPointer(elem)
	case *types.Alias:
		if !p.canName(v.Obj()) {
			return nil
		}
		return p.instance(v, v.Origin(), v.TypeArgs())
	default:
		return p.VisibleType(t)
	}
}

func (p OutputPackage) structure(t *types.Struct) types.Type {
	fields := make([]*types.Var, t.NumFields())
	tags := make([]string, len(fields))
	for i := range fields {
		field := t.Field(i)
		if !p.canDeclare(field) {
			return nil
		}
		var typ types.Type
		if field.Embedded() {
			typ = p.embeddedType(field.Type())
		} else {
			typ = p.VisibleType(field.Type())
		}
		if typ == nil {
			return nil
		}
		fields[i] = types.NewField(field.Pos(), field.Pkg(), field.Name(), typ, field.Embedded())
		tags[i] = t.Tag(i)
	}
	return types.NewStruct(fields, tags)
}

func (p OutputPackage) iface(t *types.Interface) types.Type {
	// A public embedded interface can preserve private methods.
	embedded := make([]types.Type, t.NumEmbeddeds())
	for i := range embedded {
		elem := t.EmbeddedType(i)
		embedded[i] = p.VisibleType(elem)
		if embedded[i] == nil {
			// A private interface can have only public methods.
			embedded[i] = p.VisibleType(elem.Underlying())
			if embedded[i] == nil {
				return nil
			}
		}
	}
	methods := make([]*types.Func, t.NumExplicitMethods())
	for i := range methods {
		m := t.ExplicitMethod(i)
		if !p.canDeclare(m) {
			return nil
		}
		sig := p.signature(m.Signature())
		if sig == nil {
			return nil
		}
		methods[i] = types.NewFunc(m.Pos(), m.Pkg(), m.Name(), sig)
	}
	return types.NewInterfaceType(methods, embedded).Complete()
}

// VisibleType returns a type identical to t that the output package can name.
// It returns nil if the names and aliases in t cannot express that type.
func (p OutputPackage) VisibleType(t types.Type) types.Type {
	switch v := t.(type) {
	case *types.Alias:
		// A generated variable can shadow a private alias of the output
		// package. Prefer the target of the alias.
		if obj := v.Obj(); !obj.Exported() && obj.Pkg() != nil {
			if target := p.VisibleType(v.Rhs()); target != nil {
				return target
			}
		}
		if p.canName(v.Obj()) {
			if alias := p.instance(v, v.Origin(), v.TypeArgs()); alias != nil {
				return alias
			}
		}
		return p.VisibleType(v.Rhs())
	case *types.Named:
		if !p.canName(v.Obj()) {
			return nil
		}
		return p.instance(v, v.Origin(), v.TypeArgs())
	case *types.Pointer:
		if elem := p.VisibleType(v.Elem()); elem == nil {
			return nil
		} else if elem != v.Elem() {
			return types.NewPointer(elem)
		}
	case *types.Slice:
		if elem := p.VisibleType(v.Elem()); elem == nil {
			return nil
		} else if elem != v.Elem() {
			return types.NewSlice(elem)
		}
	case *types.Array:
		if elem := p.VisibleType(v.Elem()); elem == nil {
			return nil
		} else if elem != v.Elem() {
			return types.NewArray(elem, v.Len())
		}
	case *types.Map:
		key, elem := p.VisibleType(v.Key()), p.VisibleType(v.Elem())
		if key == nil || elem == nil {
			return nil
		}
		if key != v.Key() || elem != v.Elem() {
			return types.NewMap(key, elem)
		}
	case *types.Chan:
		if elem := p.VisibleType(v.Elem()); elem == nil {
			return nil
		} else if elem != v.Elem() {
			return types.NewChan(v.Dir(), elem)
		}
	case *types.Signature:
		if sig := p.signature(v); sig != nil {
			return sig
		}
		return nil
	case *types.Struct:
		return p.structure(v)
	case *types.Interface:
		return p.iface(v)
	}
	return t
}

// PreferVisible returns VisibleType(t), or t if the output package cannot
// name it. The caller must check the type before the container uses its name.
func (p OutputPackage) PreferVisible(t types.Type) types.Type {
	if visible := p.VisibleType(t); visible != nil {
		return visible
	}
	return t
}

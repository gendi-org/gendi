package ir

import (
	"fmt"
	"go/constant"
	"go/token"
	"go/types"
	"strings"

	di "github.com/gendi-org/gendi"
	"github.com/gendi-org/gendi/internal/goliteral"
	"github.com/gendi-org/gendi/srcloc"
	"github.com/gendi-org/gendi/typeres"
)

// argResolver resolves constructor arguments
type argResolver struct {
	typeResolver TypeResolver
	sizes        types.Sizes
}

func newArgResolver(resolver TypeResolver, sizes types.Sizes) *argResolver {
	return &argResolver{typeResolver: resolver, sizes: sizes}
}

func (r *argResolver) resolveValue(container *Container, resolveSvc func(string) error, svcID string, idx int, arg di.Argument, paramType types.Type) (*Argument, error) {
	switch arg.Kind {
	case di.ArgServiceRef:
		return r.resolveServiceRef(container, svcID, idx, arg, paramType)
	case di.ArgInner:
		return nil, srcloc.Errorf(arg.SourceLoc, "service %q arg[%d]: @.inner should have been resolved by DecoratorPass", svcID, idx)
	case di.ArgParam:
		return r.resolveParam(container, svcID, idx, arg, paramType)
	case di.ArgTagged:
		return r.resolveTagged(container, svcID, idx, arg, paramType)
	case di.ArgFieldAccessService:
		return r.resolveFieldAccessServiceArg(container, resolveSvc, svcID, idx, arg, paramType)
	case di.ArgFieldAccessGo:
		return r.resolveFieldAccessGoArg(svcID, idx, arg, paramType)
	case di.ArgGoRef:
		return r.resolveGoRef(svcID, idx, arg, paramType)
	case di.ArgLiteral:
		return r.resolveLiteral(svcID, idx, arg, paramType)
	default:
		return nil, srcloc.Errorf(arg.SourceLoc, "service %q arg[%d]: unknown argument kind %d", svcID, idx, arg.Kind)
	}
}

func (r *argResolver) resolveServiceRef(container *Container, svcID string, idx int, arg di.Argument, paramType types.Type) (*Argument, error) {
	dep, ok := container.Services[arg.Value]
	if !ok {
		return nil, srcloc.Errorf(arg.SourceLoc, "service %q arg[%d]: unknown service %q", svcID, idx, arg.Value)
	}
	return &Argument{Type: paramType, Kind: ServiceRefArg, Service: dep}, nil
}

func (r *argResolver) resolveParam(container *Container, svcID string, idx int, arg di.Argument, paramType types.Type) (*Argument, error) {
	if _, _, err := ParamScalarKind(paramType); err != nil {
		return nil, srcloc.Errorf(arg.SourceLoc, "service %q arg[%d]: parameter %q: %v", svcID, idx, arg.Value, err)
	}
	param, ok := container.Parameters[arg.Value]
	if !ok {
		// The parameter might be provided at runtime. Register it alongside
		// declared parameters so every usage resolves to the same IR entry.
		param = &Parameter{Name: arg.Value}
		container.Parameters[arg.Value] = param
	}
	return &Argument{Type: paramType, Kind: ParamRefArg, Parameter: param}, nil
}

// tagShape selects the shape of a tagged collection from the type of the
// target parameter and returns the element type of that shape.
func (r *argResolver) tagShape(paramType types.Type) (TagShape, types.Type, error) {
	stringType := types.Typ[types.String]
	switch u := paramType.Underlying().(type) {
	case *types.Slice:
		return TagShapeSlice, u.Elem(), nil
	case *types.Map:
		if !types.Identical(u.Key(), stringType) {
			return 0, nil, fmt.Errorf("tagged injection requires string keys, got %s", paramType)
		}
		return TagShapeMap, u.Elem(), nil
	case *types.Signature:
		// iter.Seq2[string, T] is func(yield func(string, T) bool). The
		// callback must be an unnamed func type: with a named one, the
		// underlying types differ and iter.Seq2 does not convert.
		if u.Params().Len() == 1 && u.Results().Len() == 0 && !u.Variadic() {
			yield, ok := types.Unalias(u.Params().At(0).Type()).(*types.Signature)
			if ok && yield.Params().Len() == 2 && yield.Results().Len() == 1 && !yield.Variadic() &&
				types.Identical(yield.Results().At(0).Type(), types.Typ[types.Bool]) {
				if !types.Identical(yield.Params().At(0).Type(), stringType) {
					return 0, nil, fmt.Errorf("tagged injection requires string keys, got %s", paramType)
				}
				return TagShapeSeq2, yield.Params().At(1).Type(), nil
			}
		}
	}
	return 0, nil, fmt.Errorf("tagged injection requires []T, map[string]T or iter.Seq2[string, T], got %s", paramType)
}

func (r *argResolver) resolveTagged(container *Container, svcID string, idx int, arg di.Argument, paramType types.Type) (*Argument, error) {
	shape, elemType, err := r.tagShape(paramType)
	if err != nil {
		return nil, srcloc.Errorf(arg.SourceLoc, "service %q arg[%d]: %v", svcID, idx, err)
	}

	tag, ok := container.tags[arg.Value]
	if !ok {
		// Create tag on-demand - infer ElementType from parameter
		tag = &Tag{
			Name: arg.Value,
		}
		container.tags[arg.Value] = tag
	}

	if tag.ElementType == nil {
		// The parameter can name the type through a private alias of another
		// package, and the generated code names the element type of the tag,
		// so the alias is removed.
		tag.ElementType = types.Unalias(elemType)
	} else if !types.AssignableTo(tag.ElementType, elemType) {
		// Validate consistency if ElementType was declared or inferred earlier
		return nil, srcloc.Errorf(arg.SourceLoc, "service %q arg[%d]: tag %q element type mismatch: %s is not assignable to %s",
			svcID, idx, arg.Value, tag.ElementType, elemType)
	}
	// A slice converts its elements in a loop; a map comes from maps.Collect
	// and a sequence is passed as it is, so neither converts.
	if shape.Keyed() && !types.Identical(tag.ElementType, elemType) {
		return nil, srcloc.Errorf(arg.SourceLoc, "service %q arg[%d]: tag %q: element type %s must be identical to %s: a map or a sequence does not convert its elements",
			svcID, idx, arg.Value, tag.ElementType, elemType)
	}

	return &Argument{Type: paramType, Kind: TaggedArg, Tag: tag, TagShape: shape}, nil
}

// resolve uses the slice type for a spread. resolveSvc resolves a referenced
// service before the resolver checks its fields.
func (r *argResolver) resolve(container *Container, resolveSvc func(string) error, svcID string, idx int, arg di.Argument, paramType types.Type) (*Argument, error) {
	if arg.Spread {
		if _, ok := paramType.Underlying().(*types.Slice); !ok {
			return nil, srcloc.Errorf(arg.SourceLoc, "service %q arg[%d]: !spread: can only be used with variadic parameters, got %s", svcID, idx, paramType)
		}
		if arg.Kind == di.ArgLiteral {
			return nil, srcloc.Errorf(arg.SourceLoc, "service %q arg[%d]: !spread: inner value %q must be a service reference or tagged collection",
				svcID, idx, fmt.Sprint(arg.Literal.Value))
		}
	}

	value, err := r.resolveValue(container, resolveSvc, svcID, idx, arg, paramType)
	if err != nil || !arg.Spread {
		return value, err
	}
	return &Argument{Type: paramType, Kind: SpreadArg, Inner: value}, nil
}

func (r *argResolver) resolveFieldAccessServiceArg(container *Container, resolveSvc func(string) error, svcID string, idx int, arg di.Argument, paramType types.Type) (*Argument, error) {
	fa, err := r.resolveFieldAccessOnService(container, resolveSvc, svcID, idx, arg, arg.Value)
	if err != nil {
		return nil, err
	}
	if !types.AssignableTo(fa.ResultType, paramType) {
		return nil, srcloc.Errorf(arg.SourceLoc, "service %q arg[%d]: field access result type %s is not assignable to %s",
			svcID, idx, fa.ResultType, paramType)
	}
	return &Argument{Type: paramType, Kind: FieldAccessArg, FieldAccess: fa}, nil
}

func (r *argResolver) resolveFieldAccessGoArg(svcID string, idx int, arg di.Argument, paramType types.Type) (*Argument, error) {
	fa, err := r.resolveFieldAccessOnGoRef(svcID, idx, arg, arg.Value)
	if err != nil {
		return nil, err
	}
	if !types.AssignableTo(fa.ResultType, paramType) {
		return nil, srcloc.Errorf(arg.SourceLoc, "service %q arg[%d]: field access result type %s is not assignable to %s",
			svcID, idx, fa.ResultType, paramType)
	}
	return &Argument{Type: paramType, Kind: FieldAccessArg, FieldAccess: fa}, nil
}

func (r *argResolver) resolveGoRef(svcID string, idx int, arg di.Argument, paramType types.Type) (*Argument, error) {
	pkgPath, name, _, err := typeres.SplitQualifiedNameWithTypeParams(arg.Value)
	if err != nil {
		return nil, srcloc.WrapError(arg.SourceLoc, fmt.Sprintf("service %q arg[%d]: invalid go reference %q", svcID, idx, arg.Value), err)
	}
	obj, err := r.typeResolver.LookupVar(pkgPath, name)
	if err != nil {
		return nil, srcloc.WrapError(arg.SourceLoc, fmt.Sprintf("service %q arg[%d]", svcID, idx), err)
	}
	if c, ok := obj.(*types.Const); ok && c.Type() != types.Default(c.Type()) {
		value := untypedConstant{typ: c.Type(), value: c.Val()}
		if err := value.check(paramType, r.sizes, value.describe); err != nil {
			msg := fmt.Sprintf("service %q arg[%d]: go reference %q", svcID, idx, arg.Value)
			if types.IsInterface(paramType) {
				msg += fmt.Sprintf(" for %s", paramType)
			}
			return nil, srcloc.WrapError(arg.SourceLoc, msg, err)
		}
	} else if !types.AssignableTo(obj.Type(), paramType) {
		return nil, srcloc.Errorf(arg.SourceLoc, "service %q arg[%d]: go reference %q type %s is not assignable to %s",
			svcID, idx, arg.Value, obj.Type(), paramType)
	}
	return &Argument{Type: paramType, Kind: GoRefArg, GoRef: &GoRef{Object: obj}}, nil
}

// describeLiteral renders a literal for error messages.
func (r *argResolver) describeLiteral(lit di.Literal) string {
	switch lit.Kind {
	case di.LiteralString:
		return fmt.Sprintf("string literal %q", lit.String())
	case di.LiteralInt:
		return fmt.Sprintf("int literal %d", lit.Int())
	case di.LiteralFloat:
		return fmt.Sprintf("float literal %v", lit.Float())
	case di.LiteralBool:
		return fmt.Sprintf("bool literal %t", lit.Bool())
	case di.LiteralNull:
		return "null literal"
	default:
		return fmt.Sprintf("literal of kind %d", lit.Kind)
	}
}

// convertDurationLiteral converts a duration literal (string "1s" or int nanoseconds)
func (r *argResolver) convertDurationLiteral(lit di.Literal) (LiteralValue, error) {
	switch lit.Kind {
	case di.LiteralString:
		// Parse as duration string - will be handled by generator
		return LiteralValue{Type: DurationLiteral, Value: lit.String()}, nil
	case di.LiteralInt:
		return LiteralValue{Type: DurationLiteral, Value: lit.Int()}, nil
	default:
		return LiteralValue{}, fmt.Errorf("cannot use %s as time.Duration: duration must be string or int", r.describeLiteral(lit))
	}
}

func (r *argResolver) convertLiteral(lit di.Literal, target types.Type) (LiteralValue, error) {
	if typeres.IsDuration(target) {
		return r.convertDurationLiteral(lit)
	}

	var result LiteralValue
	var c untypedConstant
	switch lit.Kind {
	case di.LiteralString:
		v := lit.String()
		result = LiteralValue{Type: StringLiteral, Value: v}
		c.typ, c.value = types.Typ[types.UntypedString], constant.MakeString(v)
	case di.LiteralInt:
		v := lit.Int()
		result = LiteralValue{Type: IntLiteral, Value: v}
		c.typ, c.value = types.Typ[types.UntypedInt], constant.MakeInt64(v)
	case di.LiteralFloat:
		v := lit.Float()
		result = LiteralValue{Type: FloatLiteral, Value: v}
		// Go checks the emitted decimal, which can differ from the binary float64.
		c.typ = types.Typ[types.UntypedFloat]
		c.value = constant.MakeFromLiteral(goliteral.Float(v, target), token.FLOAT, 0)
		if c.value.Kind() == constant.Unknown {
			return LiteralValue{}, fmt.Errorf("cannot use %s as %s: NaN and infinities have no Go constant representation; use a !go: reference to a package-level variable instead", r.describeLiteral(lit), target)
		}
	case di.LiteralBool:
		v := lit.Bool()
		result = LiteralValue{Type: BoolLiteral, Value: v}
		c.typ, c.value = types.Typ[types.UntypedBool], constant.MakeBool(v)
	case di.LiteralNull:
		if !types.AssignableTo(types.Typ[types.UntypedNil], target) {
			return LiteralValue{}, fmt.Errorf("cannot use %s as %s: target type is not nilable", r.describeLiteral(lit), target)
		}
		return LiteralValue{Type: NullLiteral}, nil
	default:
		return LiteralValue{}, fmt.Errorf("unsupported literal kind %d", lit.Kind)
	}
	describe := func() string { return r.describeLiteral(lit) }
	if err := c.check(target, r.sizes, describe); err != nil {
		return LiteralValue{}, err
	}
	return result, nil
}

func (r *argResolver) resolveLiteral(svcID string, idx int, arg di.Argument, paramType types.Type) (*Argument, error) {
	litVal, err := r.convertLiteral(arg.Literal, paramType)
	if err != nil {
		return nil, srcloc.WrapError(arg.SourceLoc, fmt.Sprintf("service %q arg[%d]", svcID, idx), err)
	}
	return &Argument{Type: paramType, Kind: LiteralArg, Literal: litVal}, nil
}

// resolveFieldAccessOnService resolves !field:@service.Field.Chain.
// Uses longest prefix match to find the service ID, since service IDs can contain dots.
func (r *argResolver) resolveFieldAccessOnService(container *Container, resolveSvc func(string) error, svcID string, idx int, arg di.Argument, value string) (*FieldAccess, error) {
	parts := strings.Split(value, ".")
	if len(parts) < 2 {
		return nil, srcloc.Errorf(arg.SourceLoc, "service %q arg[%d]: !field:@%s requires at least one field name", svcID, idx, value)
	}

	// Longest prefix match: try progressively shorter prefixes
	var service *Service
	var fieldParts []string
	for i := len(parts) - 1; i >= 1; i-- {
		candidate := strings.Join(parts[:i], ".")
		if svc, ok := container.Services[candidate]; ok {
			service = svc
			fieldParts = parts[i:]
			break
		}
	}
	if service == nil {
		return nil, srcloc.Errorf(arg.SourceLoc, "service %q arg[%d]: !field:@%s: no matching service found", svcID, idx, value)
	}

	// The target may not be resolved yet (resolution order is not
	// dependency-aware); force it so service.Type is populated.
	if err := resolveSvc(service.ID); err != nil {
		return nil, srcloc.WrapError(arg.SourceLoc, fmt.Sprintf("service %q arg[%d]: !field:@%s", svcID, idx, value), err)
	}

	baseType := service.Type
	resultType, err := walkFieldChain(baseType, fieldParts)
	if err != nil {
		return nil, srcloc.WrapError(arg.SourceLoc, fmt.Sprintf("service %q arg[%d]: !field:@%s", svcID, idx, value), err)
	}

	return &FieldAccess{
		Service:    service,
		FieldNames: fieldParts,
		ResultType: resultType,
	}, nil
}

// resolveFieldAccessOnGoRef resolves !field:!go:pkg.Symbol.Field.Chain.
// Iteratively strips trailing dot-separated parts and tries LookupVar until
// the package-level symbol is found. The remainder becomes the field chain.
func (r *argResolver) resolveFieldAccessOnGoRef(svcID string, idx int, arg di.Argument, value string) (*FieldAccess, error) {
	parts := strings.Split(value, ".")
	if len(parts) < 3 {
		// Need at least pkg.Symbol.Field
		return nil, srcloc.Errorf(arg.SourceLoc, "service %q arg[%d]: !field:!go:%s requires at least one field name after the symbol", svcID, idx, value)
	}

	// Try progressively shorter prefixes to find the package-level symbol.
	// Minimum 2 parts for a valid qualified name (pkg.Name).
	var obj types.Object
	var fieldParts []string
	for i := len(parts) - 1; i >= 2; i-- {
		qualName := strings.Join(parts[:i], ".")
		pkgPath, name, _, err := typeres.SplitQualifiedNameWithTypeParams(qualName)
		if err != nil {
			continue
		}
		obj, err = r.typeResolver.LookupVar(pkgPath, name)
		if err != nil {
			continue
		}
		fieldParts = parts[i:]
		break
	}
	if obj == nil {
		return nil, srcloc.Errorf(arg.SourceLoc, "service %q arg[%d]: !field:!go:%s: no matching package-level symbol found", svcID, idx, value)
	}

	baseType := obj.Type()
	resultType, err := walkFieldChain(baseType, fieldParts)
	if err != nil {
		return nil, srcloc.WrapError(arg.SourceLoc, fmt.Sprintf("service %q arg[%d]: !field:!go:%s", svcID, idx, value), err)
	}

	return &FieldAccess{
		GoRef:      &GoRef{Object: obj},
		FieldNames: fieldParts,
		ResultType: resultType,
	}, nil
}

// walkFieldChain walks a chain of field names on a type, returning the final field's type.
// Pointer types are automatically dereferenced at each level.
func walkFieldChain(baseType types.Type, fieldNames []string) (types.Type, error) {
	if len(fieldNames) == 0 {
		return nil, fmt.Errorf("empty field chain")
	}

	currentType := baseType
	for _, fieldName := range fieldNames {
		// Dereference pointer types
		for {
			ptr, ok := currentType.(*types.Pointer)
			if !ok {
				break
			}
			currentType = ptr.Elem()
		}

		obj, _, _ := types.LookupFieldOrMethod(currentType, true, nil, fieldName)
		if obj == nil {
			return nil, fmt.Errorf("field %q not found on type %s", fieldName, currentType)
		}
		field, ok := obj.(*types.Var)
		if !ok || !field.IsField() {
			return nil, fmt.Errorf("%q is not a field on type %s", fieldName, currentType)
		}
		if !field.Exported() {
			return nil, fmt.Errorf("field %q on type %s is not exported", fieldName, currentType)
		}
		currentType = field.Type()
	}
	return currentType, nil
}

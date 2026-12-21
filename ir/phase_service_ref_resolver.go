package ir

import (
	"go/types"

	di "github.com/gendi-org/gendi"
	"github.com/gendi-org/gendi/srcloc"
	"github.com/gendi-org/gendi/xmaps"
)

// serviceRefResolverPhase needs the result types of all constructors.
// A service can refer to a constructor that GenDI resolves later.
type serviceRefResolverPhase struct{}

func (p *serviceRefResolverPhase) unwrapPrivateAliases(t types.Type) types.Type {
	for {
		alias, ok := t.(*types.Alias)
		if !ok || alias.Obj().Pkg() == nil || alias.Obj().Exported() {
			return t
		}
		t = alias.Rhs()
	}
}

func (p *serviceRefResolverPhase) sliceConversion(from, to types.Type) *SliceConversion {
	src, srcOK := from.Underlying().(*types.Slice)
	dst, dstOK := to.Underlying().(*types.Slice)
	if !srcOK || !dstOK || !types.AssignableTo(src.Elem(), dst.Elem()) {
		return nil
	}

	target := p.unwrapPrivateAliases(to)
	if named, ok := target.(*types.Named); ok && !named.Obj().Exported() {
		// An unnamed slice also fits a private parameter type in another package.
		target = dst
	}
	if slice, ok := target.(*types.Slice); ok {
		target = types.NewSlice(p.unwrapPrivateAliases(slice.Elem()))
	}
	return &SliceConversion{
		Target:       target,
		CopyElements: !types.Identical(src.Elem(), dst.Elem()),
	}
}

func (p *serviceRefResolverPhase) Apply(cfg *di.Config, container *Container) error {
	for _, id := range xmaps.OrderedKeys(container.Services) {
		svc := container.Services[id]
		if svc.Constructor == nil {
			continue
		}
		for i, arg := range svc.Constructor.Args {
			if arg.Kind == SpreadArg {
				arg = arg.Inner
			}
			if arg.Kind != ServiceRefArg || types.AssignableTo(arg.Service.Type, arg.Type) {
				continue
			}
			arg.Conversion = p.sliceConversion(arg.Service.Type, arg.Type)
			if arg.Conversion == nil {
				loc := cfg.Services[id].Constructor.Args[i].SourceLoc
				return srcloc.Errorf(loc, "service %q arg[%d]: service %q type %s is not assignable to %s",
					id, i, arg.Service.ID, arg.Service.Type, arg.Type)
			}
		}
	}
	return nil
}

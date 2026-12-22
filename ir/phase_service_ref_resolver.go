package ir

import (
	"go/types"

	di "github.com/gendi-org/gendi"
	"github.com/gendi-org/gendi/srcloc"
	"github.com/gendi-org/gendi/typeres"
	"github.com/gendi-org/gendi/xmaps"
)

// serviceRefResolverPhase needs the result types of all constructors.
// A service can refer to a constructor that GenDI resolves later.
type serviceRefResolverPhase struct {
	outputPkg typeres.OutputPackage
}

func (p *serviceRefResolverPhase) sliceConversion(from, to types.Type) *SliceConversion {
	src, srcOK := from.Underlying().(*types.Slice)
	dst, dstOK := to.Underlying().(*types.Slice)
	if !srcOK || !dstOK || !types.AssignableTo(src.Elem(), dst.Elem()) {
		return nil
	}

	target := p.outputPkg.VisibleType(to)
	if named, ok := target.(*types.Named); target == nil || ok && !named.Obj().Exported() {
		// An unnamed slice also fits a private parameter type.
		target = p.outputPkg.PreferVisible(dst)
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

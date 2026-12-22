package ir

import (
	"cmp"
	"fmt"
	"go/types"
	"strings"

	di "github.com/gendi-org/gendi"
	"github.com/gendi-org/gendi/srcloc"
	"github.com/gendi-org/gendi/typeres"
)

// outputTypePhase selects a name that the output package can use for each type
// in the generated code. It runs after unreachablePrunePhase: the generated
// code does not contain the types of an unreachable service.
type outputTypePhase struct {
	outputPkg typeres.OutputPackage
}

func (p *outputTypePhase) resolveArg(arg *Argument) error {
	switch arg.Kind {
	case SpreadArg:
		return p.resolveArg(arg.Inner)
	case ParamRefArg:
		_, needsConversion, err := ParamScalarKind(arg.Type)
		if err != nil || !needsConversion {
			return err
		}
		target := p.outputPkg.VisibleType(arg.Type)
		if target == nil {
			return fmt.Errorf("the output package cannot name parameter type %s", arg.Type)
		}
		arg.Type = target
	case ServiceRefArg:
		if arg.Conversion != nil && p.outputPkg.VisibleType(arg.Conversion.Target) == nil {
			return fmt.Errorf("the output package cannot name slice type %s", arg.Conversion.Target)
		}
	case TaggedArg:
		elems := []types.Type{arg.Tag.ElementType}
		if arg.Conversion != nil {
			elems = append(elems, arg.Conversion.Target.Underlying().(*types.Slice).Elem())
		}
		for _, elem := range elems {
			if p.outputPkg.VisibleType(elem) == nil {
				return fmt.Errorf("tag %q: the output package cannot name element type %s", arg.Tag.Name, elem)
			}
		}
	}
	return nil
}

func (p *outputTypePhase) visibleType(svc *Service, typ types.Type) types.Type {
	if t := p.outputPkg.VisibleType(typ); t != nil {
		return t
	}
	// A tag can supply a public alias for a private result. A wider
	// interface would change the getter type for other consumers.
	for _, entry := range svc.Tags {
		if elem := entry.Tag.ElementType; elem != nil && types.Identical(typ, elem) {
			return p.outputPkg.VisibleType(elem)
		}
	}
	return nil
}

func (p *outputTypePhase) resolveService(cfg *di.Config, svc *Service) error {
	service, declared := cfg.Services[svc.ID]
	t := p.visibleType(svc, svc.Type)
	if t == nil {
		if !declared {
			// Only a public tag comes here. resolveArg checks the other tags.
			name := strings.TrimPrefix(svc.ID, tagServicePrefix)
			return srcloc.Errorf(cfg.Tags[name].SourceLoc, "tag %q: the output package cannot name element type %s",
				name, svc.Constructor.TypeArgs[0])
		}
		return srcloc.Errorf(service.SourceLoc, "service %q: the output package cannot name return type %s", svc.ID, svc.Type)
	}
	svc.Type = t

	// Inlined constructors use the result type in literals and make calls.
	cons := svc.Constructor
	cons.ResultType = t
	for i, arg := range cons.TypeArgs {
		visible := p.visibleType(svc, arg)
		if visible == nil {
			loc := cmp.Or(service.Constructor.SourceLoc, service.SourceLoc)
			return srcloc.Errorf(loc, "service %q constructor.func: the output package cannot name type argument %s", svc.ID, arg)
		}
		cons.TypeArgs[i] = visible
	}
	return nil
}

func (p *outputTypePhase) Apply(cfg *di.Config, container *Container) error {
	// Check the arguments first. They have the location of the consumer for a
	// type that the sequence service of a tag also contains.
	for svc := range container.ServicesPostOrder() {
		if svc.IsAlias() {
			continue
		}
		for i, arg := range svc.Constructor.Args {
			if err := p.resolveArg(arg); err != nil {
				loc := cfg.Services[svc.ID].Constructor.Args[i].SourceLoc
				return srcloc.Errorf(loc, "service %q arg[%d]: %v", svc.ID, i, err)
			}
		}
	}
	// Resolve each target before its service aliases.
	for svc := range container.ServicesPostOrder() {
		if svc.IsAlias() {
			svc.Type = svc.Alias.Type
			continue
		}
		if err := p.resolveService(cfg, svc); err != nil {
			return err
		}
	}
	return nil
}

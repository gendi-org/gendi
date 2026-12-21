package ir

import (
	"fmt"
	"go/types"

	di "github.com/gendi-org/gendi"
	"github.com/gendi-org/gendi/parameters"
	"github.com/gendi-org/gendi/srcloc"
	"github.com/gendi-org/gendi/xmaps"
)

// paramDefaultValidatorPhase checks every declared parameter default against
// the target type of each injection site by executing the standard caster,
// so conversion failures surface at generation time instead of runtime.
// Runtime-provided values remain checked at construction time.
type paramDefaultValidatorPhase struct {
	sizes types.Sizes
}

func (p *paramDefaultValidatorPhase) castDefault(lit di.Literal, target types.Type) error {
	var raw any
	switch lit.Kind {
	case di.LiteralString:
		raw = lit.String()
	case di.LiteralInt:
		raw = lit.Int()
	case di.LiteralFloat:
		raw = lit.Float()
	case di.LiteralBool:
		raw = lit.Bool()
	default:
		return fmt.Errorf("unsupported default literal kind %d", lit.Kind)
	}
	kind, _, err := ParamScalarKind(target)
	if err != nil {
		return err
	}
	// ToInt and ToUint use the word size of the generator. Check the
	// equivalent fixed-width type without changing the runtime method.
	checkKind := kind
	switch kind {
	case parameters.ScalarInt:
		checkKind = parameters.ScalarInt64
		if p.sizes.Sizeof(target) == 4 {
			checkKind = parameters.ScalarInt32
		}
	case parameters.ScalarUint:
		checkKind = parameters.ScalarUint64
		if p.sizes.Sizeof(target) == 4 {
			checkKind = parameters.ScalarUint32
		}
	}
	_, err = checkKind.Cast(parameters.StandardCaster{}, raw)
	if err != nil && checkKind != kind {
		return fmt.Errorf("%s on a %d-bit target: %w", target, 8*p.sizes.Sizeof(target), err)
	}
	return err
}

func (p *paramDefaultValidatorPhase) validateArg(cfg *di.Config, svcID string, idx int, arg *Argument) error {
	if arg == nil {
		return nil
	}
	if arg.Kind == SpreadArg {
		return p.validateArg(cfg, svcID, idx, arg.Inner)
	}
	if arg.Kind != ParamRefArg || arg.Parameter == nil {
		return nil
	}
	decl, ok := cfg.Parameters[arg.Parameter.Name]
	if !ok {
		return nil // runtime-only parameter; the value is checked at construction time
	}
	if err := p.castDefault(decl.Value, arg.Type); err != nil {
		return srcloc.Errorf(decl.SourceLoc, "service %q arg[%d]: parameter %q default: %v",
			svcID, idx, arg.Parameter.Name, err)
	}
	return nil
}

func (p *paramDefaultValidatorPhase) Apply(cfg *di.Config, container *Container) error {
	for _, id := range xmaps.OrderedKeys(container.Services) {
		svc := container.Services[id]
		if svc.Constructor == nil {
			continue
		}
		for i, arg := range svc.Constructor.Args {
			if err := p.validateArg(cfg, svc.ID, i, arg); err != nil {
				return err
			}
		}
	}
	return nil
}

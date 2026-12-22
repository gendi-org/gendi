package ir

import (
	"errors"
	"fmt"
	"go/types"

	di "github.com/gendi-org/gendi"
	"github.com/gendi-org/gendi/typeres"
)

// TypeResolver resolves type strings to Go types.
type TypeResolver interface {
	// Sizes returns the type sizes for the target architecture.
	Sizes() types.Sizes
	LookupType(typeStr string) (types.Type, error)
	LookupFunc(pkgPath, name string) (*types.Func, error)
	LookupMethod(recv types.Type, name string) (*types.Func, error)
	LookupVar(pkgPath, name string) (types.Object, error)
	// InstantiateFunc instantiates a generic function with the given type arguments.
	// Returns the instantiated signature. typeArgs are type strings to resolve.
	InstantiateFunc(fn *types.Func, typeArgs []string) (*types.Signature, []types.Type, error)
}

// Builder constructs an IR Container from raw config.
type Builder struct {
	phases []Phase
}

// NewBuilder creates a new IR builder. The IR names only the types that
// outputPkg can use.
func NewBuilder(resolver TypeResolver, outputPkg typeres.OutputPackage) *Builder {
	sizes := resolver.Sizes()
	phases := []Phase{
		// Phase 1: Build foundational structures
		&parameterPhase{},
		&tagPhase{resolver: resolver, outputPkg: outputPkg},
		&servicePhase{},

		// Phase 2: Resolve constructors
		&constructorResolverPhase{typeResolver: resolver, argResolver: newArgResolver(resolver, sizes)},
		&serviceRefResolverPhase{outputPkg: outputPkg},
		&autoTagPhase{},
		// Each tag collection becomes a service before the dependency check.
		&tagDesugarPhase{resolver: resolver, outputPkg: outputPkg},
		// Build dependency graph for all services (requires desugared tags)
		&dependencyBuilderPhase{},

		// Phase 3: Validate and analyze
		&validatorPhase{},
		&paramDefaultValidatorPhase{sizes: sizes},

		// Phase 4: Optimizations
		&unreachablePrunePhase{},
		&unusedParamPrunePhase{},
		&sharedOptimizerPhase{},

		// Phase 5: Select the type names for the generated code
		&outputTypePhase{outputPkg: outputPkg},
	}
	return &Builder{
		phases: phases,
	}
}

// Build constructs the IR Container using a multi-phase approach.
func (b *Builder) Build(cfg *di.Config) (*Container, error) {
	if cfg.Services == nil || len(cfg.Services) == 0 {
		return nil, errors.New("no services defined")
	}

	result := NewContainer()

	for _, phase := range b.phases {
		if err := phase.Apply(cfg, result); err != nil {
			return nil, fmt.Errorf("phase %T apply: %w", phase, err)
		}
	}

	return result, nil
}

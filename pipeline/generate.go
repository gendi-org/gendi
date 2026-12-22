package pipeline

import (
	"fmt"

	di "github.com/gendi-org/gendi"
	"github.com/gendi-org/gendi/generator"
)

// Emit compiles a DI config and emits generated Go source code.
// Options must be finalized before calling Emit (via Options.Finalize()).
func Emit(cfg *di.Config, opts Options) ([]byte, error) {
	compiled, err := Build(cfg, opts)
	if err != nil {
		return nil, err
	}

	irConverter := generator.NewIRConverter(compiled.TypeResolver)
	genCtx, err := irConverter.Convert(compiled.IR)
	if err != nil {
		return nil, err
	}

	names, err := outputPackage{file: opts.Out, name: opts.Package}.declaredNames()
	if err != nil {
		return nil, fmt.Errorf("read output package declarations: %w", err)
	}

	identGenerator := generator.NewIdentGenerator()

	return generator.NewGenerator(identGenerator).
		Generate(
			generator.Options{
				Package:       opts.Package,
				Container:     opts.Container,
				BuildTags:     opts.BuildConstraint(),
				OutputPkgPath: opts.OutputPkgPath,
				OutputNames:   names,
			},
			compiled.Config, genCtx,
		)
}

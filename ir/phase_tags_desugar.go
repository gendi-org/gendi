package ir

import (
	"fmt"
	"go/types"

	di "github.com/gendi-org/gendi"
	"github.com/gendi-org/gendi/srcloc"
	"github.com/gendi-org/gendi/xmaps"
)

const (
	// tagServicePrefix is the ID prefix of the sequence service of a tag.
	tagServicePrefix = "__tagged_with."
	// StdlibPkgPath is the package of stdlib.MakeSeq2, which builds the
	// collection of a tag. The pipeline loads this package before the IR
	// phases, and the generator inlines the calls to MakeSeq2.
	StdlibPkgPath = "github.com/gendi-org/gendi/stdlib"
)

// tagDesugarPhase transforms each tag into one regular service: a sequence of
// key and service, built by stdlib.MakeSeq2. The generator converts the
// sequence to the shape of each consumer at the injection site.
// After this phase, container.tags is empty and every TaggedArg refers to
// the sequence service of its tag through Argument.Service.
type tagDesugarPhase struct {
	resolver TypeResolver
}

// canInstantiate reports whether createTagService supports the element type.
// The resolver does not find literals of function, struct, and interface types.
func (p *tagDesugarPhase) canInstantiate(elem types.Type) bool {
	_, err := p.resolver.LookupType(types.TypeString(elem, nil))
	return err == nil
}

func (p *tagDesugarPhase) createTagService(tag *Tag, entries []*ServiceTag) (*Service, error) {
	fn, err := p.resolver.LookupFunc(StdlibPkgPath, "MakeSeq2")
	if err != nil {
		return nil, fmt.Errorf("lookup stdlib.MakeSeq2: %w", err)
	}

	elemTypeStr := types.TypeString(tag.ElementType, nil)
	sig, typeArgs, err := p.resolver.InstantiateFunc(fn, []string{elemTypeStr})
	if err != nil {
		return nil, fmt.Errorf("instantiate MakeSeq2[%s]: %w", elemTypeStr, err)
	}

	// MakeSeq2 takes the keys first, then one service per key.
	keys := make([]string, len(entries))
	args := make([]*Argument, len(entries)+1)
	for i, entry := range entries {
		keys[i] = entry.Key
		args[i+1] = &Argument{
			Kind:    ServiceRefArg,
			Type:    entry.Service.Type,
			Service: entry.Service,
		}
	}
	args[0] = &Argument{
		Kind:    LiteralArg,
		Type:    types.NewSlice(types.Typ[types.String]),
		Literal: LiteralValue{Type: StringsLiteral, Value: keys},
	}

	params := make([]types.Type, sig.Params().Len())
	for i := range params {
		params[i] = sig.Params().At(i).Type() // the variadic param is the slice type
	}

	return &Service{
		ID:     tagServicePrefix + tag.Name,
		Type:   sig.Results().At(0).Type(),
		Public: tag.Public,
		Constructor: &Constructor{
			Kind:       FuncConstructor,
			Func:       fn,
			TypeArgs:   typeArgs,
			Args:       args,
			Params:     params,
			ResultType: sig.Results().At(0).Type(),
			Variadic:   true,
		},
	}, nil
}

func (p *tagDesugarPhase) Apply(_ *di.Config, container *Container) error {
	for _, name := range xmaps.OrderedKeys(container.tags) {
		builder := container.tags[name]
		if !builder.needsCollection() {
			continue
		}
		entries, err := builder.collectionEntries(p.canInstantiate)
		if err != nil {
			return err
		}
		svc, err := p.createTagService(builder.tag, entries)
		if err != nil {
			return srcloc.WrapError(builder.elementTypeLoc(), fmt.Sprintf("tag %q", name), err)
		}
		container.Services[svc.ID] = svc
		builder.bind(svc)
	}
	container.tags = nil
	return nil
}

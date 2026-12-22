package ir

import (
	"fmt"
	"go/types"

	di "github.com/gendi-org/gendi"
	"github.com/gendi-org/gendi/srcloc"
	"github.com/gendi-org/gendi/typeres"
	"github.com/gendi-org/gendi/xmaps"
)

// tagPhase builds tags from config
type tagPhase struct {
	resolver  TypeResolver
	outputPkg typeres.OutputPackage
}

// Apply converts config tags to IR tags
func (p *tagPhase) Apply(cfg *di.Config, container *Container) error {
	for _, name := range xmaps.OrderedKeys(cfg.Tags) {
		tag := cfg.Tags[name]
		if tag.Autoconfigure {
			if tag.ElementType == "" {
				return srcloc.Errorf(tag.SourceLoc, "tag %q autoconfigure requires element_type", name)
			}
			if tag.SortBy != "" {
				return srcloc.Errorf(tag.SourceLoc, "tag %q autoconfigure cannot be used with sort_by", name)
			}
		}
		if tag.SortBy == di.TagAttributeID {
			return srcloc.Errorf(tag.SourceLoc, "tag %q sort_by cannot use the reserved attribute %q", name, di.TagAttributeID)
		}
		if tag.Public && tag.ElementType == "" {
			return srcloc.Errorf(tag.SourceLoc, "tag %q public requires element_type", name)
		}
		irTag := container.tagBuilderFor(name).tag
		irTag.SortBy = tag.SortBy
		irTag.Public = tag.Public
		irTag.Autoconfigure = tag.Autoconfigure
		if tag.ElementType != "" {
			elemType, err := p.resolver.LookupType(tag.ElementType)
			if err != nil {
				return srcloc.WrapError(tag.SourceLoc, fmt.Sprintf("tag %q element_type", name), err)
			}
			if tag.Autoconfigure {
				if _, ok := elemType.Underlying().(*types.Interface); !ok {
					return srcloc.Errorf(tag.SourceLoc, "tag %q autoconfigure element_type must be an interface", name)
				}
			}
			irTag.ElementType = p.outputPkg.PreferVisible(elemType)
		}
	}
	return nil
}

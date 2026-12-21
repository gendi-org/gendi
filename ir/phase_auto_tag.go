package ir

import (
	"cmp"
	"go/types"
	"slices"

	di "github.com/gendi-org/gendi"
	"github.com/gendi-org/gendi/xmaps"
)

type autoTagPhase struct{}

func (p *autoTagPhase) Apply(_ *di.Config, container *Container) error {
	var ids []string
	for _, name := range xmaps.OrderedKeys(container.tags) {
		builder := container.tags[name]
		tag := builder.tag
		if !tag.Autoconfigure {
			continue
		}
		if ids == nil {
			ids = xmaps.OrderedKeys(container.Services)
		}

		existing := make(map[*Service]bool, len(tag.Entries))
		for _, entry := range tag.Entries {
			existing[entry.Service] = true
		}
		for _, id := range ids {
			svc := container.Services[id]
			if !svc.Autoconfigure || svc.IsAlias() || existing[svc] {
				continue
			}
			if types.AssignableTo(svc.Type, tag.ElementType) {
				builder.addEntry(&ServiceTag{Service: svc, Key: svc.TagKey})
			}
		}

		// Keep explicit entries of the same service in declaration order.
		slices.SortStableFunc(tag.Entries, func(a, b *ServiceTag) int {
			return cmp.Compare(a.Service.ID, b.Service.ID)
		})
	}
	return nil
}

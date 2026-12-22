package ir

import (
	"go/types"
	"slices"

	"github.com/gendi-org/gendi/srcloc"
)

type tagConsumer struct {
	serviceID string
	index     int
	loc       *srcloc.Location
	arg       *Argument
	elem      types.Type
}

func (c tagConsumer) accepts(elem types.Type) bool {
	if c.arg.TagShape.Keyed() {
		return types.Identical(elem, c.elem)
	}
	return types.AssignableTo(elem, c.elem)
}

func (c tagConsumer) mismatch(elem types.Type) error {
	if !types.AssignableTo(elem, c.elem) {
		return srcloc.Errorf(c.loc, "service %q arg[%d]: tag %q element type mismatch: %s is not assignable to %s",
			c.serviceID, c.index, c.arg.Tag.Name, elem, c.elem)
	}
	return srcloc.Errorf(c.loc, "service %q arg[%d]: tag %q: element type %s must be identical to %s: a map or a sequence does not convert its elements",
		c.serviceID, c.index, c.arg.Tag.Name, elem, c.elem)
}

func (c tagConsumer) resolveSlice(candidates []types.Type) {
	elem := c.arg.Tag.ElementType
	if !types.Identical(elem, c.elem) {
		// Another consumer can supply an accessible alias for this type.
		i := slices.IndexFunc(candidates, func(t types.Type) bool { return types.Identical(t, c.elem) })
		elem = candidates[i]
	}
	// The target is an unnamed slice: the named type of the parameter can be
	// private to another package.
	c.arg.Conversion = &SliceConversion{Target: types.NewSlice(elem), CopyElements: true}
}

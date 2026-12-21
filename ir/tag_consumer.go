package ir

import (
	"go/types"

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

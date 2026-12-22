package ir

import (
	"cmp"
	"fmt"
	"go/types"
	"slices"
	"strings"

	"github.com/gendi-org/gendi/srcloc"
)

// tagBuilder keeps the consumers only until each argument has its sequence
// service. The arguments and service entries retain the same resolved Tag.
type tagBuilder struct {
	tag       *Tag
	consumers []tagConsumer
}

func newTagBuilder(name string) *tagBuilder {
	return &tagBuilder{tag: &Tag{Name: name}}
}

func (b *tagBuilder) addEntry(entry *ServiceTag) {
	entry.Tag = b.tag
	entry.Service.Tags = append(entry.Service.Tags, entry)
	b.tag.Entries = append(b.tag.Entries, entry)
}

func (b *tagBuilder) addConsumer(c tagConsumer) (*Argument, error) {
	c.arg.Tag = b.tag
	if elem := b.tag.ElementType; elem != nil && !c.accepts(elem) {
		return nil, c.mismatch(elem)
	}
	b.consumers = append(b.consumers, c)
	return c.arg, nil
}

func (b *tagBuilder) needsCollection() bool {
	return b.tag.ElementType != nil || len(b.consumers) != 0
}

// serviceType returns the type that all tagged services have, or nil.
func (b *tagBuilder) serviceType() types.Type {
	var common types.Type
	for _, entry := range b.tag.Entries {
		if common == nil {
			common = entry.Service.Type
		} else if !types.Identical(common, entry.Service.Type) {
			return nil
		}
	}
	return common
}

// candidates returns the element types that the consumers request. Types that
// canInstantiate rejects come last: if no other type fits, the error names one
// of them. Two candidates can be different names for the same type.
func (b *tagBuilder) candidates(canInstantiate func(types.Type) bool) []types.Type {
	var supported, unsupported []types.Type
	for _, c := range b.consumers {
		elem := unwrapPrivateAliases(types.Unalias(c.elem))
		if canInstantiate(elem) {
			supported = append(supported, elem)
		} else {
			unsupported = append(unsupported, elem)
		}
	}
	// Distinct interfaces can have the same method set. Sort by type name, so
	// a change to a service ID cannot change the inferred type.
	byName := func(x, y types.Type) int { return strings.Compare(x.String(), y.String()) }
	slices.SortFunc(supported, byName)
	slices.SortFunc(unsupported, byName)

	// A conversion between a defined type and its underlying type changes the
	// dynamic type that an interface consumer gets. Prefer the type that the
	// services already have.
	if common := b.serviceType(); common != nil {
		i := slices.IndexFunc(supported, func(t types.Type) bool { return types.Identical(t, common) })
		if i > 0 {
			supported[0], supported[i] = supported[i], supported[0]
		}
	}
	return append(supported, unsupported...)
}

func (b *tagBuilder) validateEntries(elem types.Type) error {
	for _, entry := range b.tag.Entries {
		svc := entry.Service
		if !types.AssignableTo(svc.Type, elem) {
			return srcloc.Errorf(entry.SourceLoc, "service %q with tag %q: type %s is not assignable to %s",
				svc.ID, b.tag.Name, svc.Type, elem)
		}
	}
	return nil
}

func (b *tagBuilder) resolveElementType(canInstantiate func(types.Type) bool) error {
	if b.tag.ElementType != nil {
		return b.validateEntries(b.tag.ElementType)
	}

	var mismatch error
	for _, elem := range b.candidates(canInstantiate) {
		if slices.ContainsFunc(b.consumers, func(c tagConsumer) bool { return !c.accepts(elem) }) {
			continue
		}

		// A named type and its unnamed underlying type can both fit all
		// consumers. Only one of them may accept every service.
		if err := b.validateEntries(elem); err != nil {
			mismatch = err
			continue
		}
		b.tag.ElementType = elem
		return nil
	}
	if mismatch != nil {
		return mismatch
	}

	uses := make([]string, len(b.consumers))
	for i, c := range b.consumers {
		uses[i] = fmt.Sprintf("service %q arg[%d] (%s)", c.serviceID, c.index, c.arg.Type)
	}
	return srcloc.Errorf(b.consumers[0].loc, "tag %q: cannot infer element_type for %s", b.tag.Name, strings.Join(uses, ", "))
}

// elementTypeLoc returns the location of a consumer that requests the element
// type, or nil.
func (b *tagBuilder) elementTypeLoc() *srcloc.Location {
	for _, c := range b.consumers {
		if types.Identical(c.elem, b.tag.ElementType) {
			return c.loc
		}
	}
	return nil
}

// sortEntries returns the entries of the tag in collection order: descending
// by the sort_by attribute when the tag has one, then by service ID, then by
// key, which orders two entries of one service.
func (b *tagBuilder) sortEntries() []*ServiceTag {
	tag := b.tag
	sorted := slices.Clone(tag.Entries)
	slices.SortFunc(sorted, func(a, b *ServiceTag) int {
		if tag.SortBy != "" && a.SortKey != b.SortKey {
			return cmp.Compare(b.SortKey, a.SortKey) // Descending order
		}
		return cmp.Or(cmp.Compare(a.Service.ID, b.Service.ID), cmp.Compare(a.Key, b.Key))
	})
	return sorted
}

// validateKeys rejects a repeated key: a map would keep only one of the
// entries. The entries are in collection order.
func (b *tagBuilder) validateKeys(entries []*ServiceTag) error {
	first := make(map[string]*ServiceTag, len(entries))
	for _, entry := range entries {
		prev, ok := first[entry.Key]
		if !ok {
			first[entry.Key] = entry
			continue
		}
		// An autoconfigured entry has no location; the other entry has one.
		// Two autoconfigured entries cannot have the same key: the key is the
		// ID of the service, or the ID of the alias that the service replaces
		// as a decorator, and these IDs are all different.
		loc := entry.SourceLoc
		if loc == nil {
			loc = prev.SourceLoc
		}
		if prev.Service == entry.Service {
			return srcloc.Errorf(loc, "tag %q: service %q has the same key %q in two entries",
				b.tag.Name, entry.Service.ID, entry.Key)
		}
		return srcloc.Errorf(loc, "tag %q: services %q and %q have the same key %q",
			b.tag.Name, prev.Service.ID, entry.Service.ID, entry.Key)
	}
	return nil
}

func (b *tagBuilder) collectionEntries(canInstantiate func(types.Type) bool) ([]*ServiceTag, error) {
	if err := b.resolveElementType(canInstantiate); err != nil {
		return nil, err
	}
	for _, c := range b.consumers {
		if c.arg.TagShape == TagShapeSlice {
			c.resolveSlice()
		}
	}
	entries := b.sortEntries()
	// A slice consumer does not see the keys.
	if !b.tag.Public && !slices.ContainsFunc(b.consumers, func(c tagConsumer) bool { return c.arg.TagShape.Keyed() }) {
		return entries, nil
	}
	if err := b.validateKeys(entries); err != nil {
		return nil, err
	}
	return entries, nil
}

func (b *tagBuilder) bind(svc *Service) {
	for _, consumer := range b.consumers {
		consumer.arg.Service = svc
	}
}

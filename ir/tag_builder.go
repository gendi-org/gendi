package ir

import (
	"cmp"
	"go/types"
	"slices"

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
	if elem := b.tag.ElementType; elem == nil {
		b.tag.ElementType = types.Unalias(c.elem)
	} else if !c.accepts(elem) {
		return nil, c.mismatch(elem)
	}
	b.consumers = append(b.consumers, c)
	return c.arg, nil
}

func (b *tagBuilder) needsCollection() bool {
	return b.tag.ElementType != nil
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

func (b *tagBuilder) collectionEntries() ([]*ServiceTag, error) {
	if err := b.validateEntries(b.tag.ElementType); err != nil {
		return nil, err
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

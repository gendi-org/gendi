package lib

import "test/lib/internal/impl"

type hiddenPort struct{}
type Port = hiddenPort
type hidden = int
type Record = struct{ id int }

func New[T any]() T {
	var zero T
	return zero
}

func NewRecord() struct{ id int } {
	return Record{id: 42}
}

type Box[T any] struct{ Value T }
type Entry struct{ Box[struct{ X int }] }

func Entries() []Entry {
	var entry Entry
	entry.Value.X = 42
	return []Entry{entry}
}

func Count(
	ports map[string]*hiddenPort,
	names []impl.Name,
	callbacks []func(hidden, ...hidden) hidden,
	records []struct{ id int },
	entries []struct{ Box[struct{ X int }] },
) int {
	if len(records) != 1 || records[0].id != 42 {
		panic("the collection must preserve the private field")
	}
	if entries[0].Value.X != 42 {
		panic("the slice conversion must preserve the embedded field")
	}
	return len(ports) + len(names) + len(callbacks) + len(records)
}

func NewID(id impl.ID) *impl.ID { return &id }

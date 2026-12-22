package main

import "test/handlers"

// The container can name local and handlers.Public. It cannot name handlers.hidden.
type local = handlers.Public

// A generated receiver has the name of this private alias.
type c = int

func NewAdapter(items []local, count int, records []struct{ id int }, values []c) handlers.Handler {
	if count != 2 || len(records) != 0 || len(values) != 0 {
		panic("unexpected collection sizes")
	}
	return items[0]
}

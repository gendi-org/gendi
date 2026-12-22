package impl

import "test/lib/model"

type Name = string

// ID is not accessible for the container, but its target is.
type ID = model.ID

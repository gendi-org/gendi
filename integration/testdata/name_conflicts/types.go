package main

import (
	"fmt"

	"test/c"
	m "test/model"
)

// The generated file imports test/model, so it must use a different name.
type model int

func NewResult(ids []c.ID, models []m.ID) string {
	return fmt.Sprint(len(ids) + len(models))
}

package main

import (
	"fmt"

	"test/c"
)

func NewResult(ids []c.ID) string {
	return fmt.Sprint(len(ids))
}

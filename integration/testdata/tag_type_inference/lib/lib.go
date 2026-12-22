// Package lib is in another package than the container. Its constructors
// request the same tags with different element types.
package lib

import (
	"fmt"
	"io"
)

type List []int

type ints = []int

func NewList() List { return List{1} }

func NewInts() []int { return []int{2} }

func NewCloser() io.Closer { return io.NopCloser(nil) }

func Describe(aliases []ints, lists []List, boxed []any) string {
	return fmt.Sprintf("%d %d %T", len(aliases), len(lists), boxed[0])
}

type text = string

func NewWords() []string { return []string{"a"} }

func CountWords(aliases [][]text, words [][]string) int { return len(aliases) + len(words) }

type Callback = func()

func NewCallbacks() []func() { return []func(){func() {}} }

func CountCallbacks(unnamed [][]func(), named [][]Callback) int { return len(unnamed) + len(named) }

func CountClosers(named []io.Closer, unnamed []interface{ Close() error }) int {
	return len(named) + len(unnamed)
}

func NewPoint() struct{ X int } { return struct{ X int }{X: 3} }

func SumPoints(points []struct{ X int }) int {
	sum := 0
	for _, point := range points {
		sum += point.X
	}
	return sum
}

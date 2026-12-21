package ir

import "go/types"

// SliceConversion specifies the Go type that the generated code must use.
// CopyElements requires a new slice. A direct conversion preserves the array.
type SliceConversion struct {
	Target       types.Type
	CopyElements bool
}

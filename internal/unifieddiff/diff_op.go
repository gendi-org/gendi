package unifieddiff

// diffOp is one line of an edit script. The text includes the line feed of
// the line, if the line has one.
type diffOp struct {
	kind diffKind
	text string
}

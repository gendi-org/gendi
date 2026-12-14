package unifieddiff

// diffKind tells what an edit script does with a line. Its value is the
// character that the line gets in a unified diff.
type diffKind byte

const (
	diffKeep   diffKind = ' '
	diffRemove diffKind = '-'
	diffAdd    diffKind = '+'
)

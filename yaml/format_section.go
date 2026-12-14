package yaml

// section is the part of the config schema that a node is in. It selects the
// order of keys and the rule for blank lines.
type section int

const (
	sectionGeneric section = iota
	sectionRoot
	sectionServices
	sectionService
	sectionConstructor
	sectionServiceTags
	sectionServiceTag
	sectionTagDecls
	sectionTagDecl
	sectionImports
	sectionImport
)

package yaml

import (
	"cmp"
	"slices"

	"github.com/goccy/go-yaml/ast"
)

// formatScope tells the formatter where a node is in the config.
type formatScope struct {
	section section
	// service is true inside the definition of one service.
	service bool
}

// child returns the scope of the value of the key in a mapping of scope s.
func (s formatScope) child(key string) formatScope {
	switch s.section {
	case sectionRoot:
		switch key {
		case "imports":
			return formatScope{section: sectionImports}
		case "tags":
			return formatScope{section: sectionTagDecls}
		case "services":
			return formatScope{section: sectionServices}
		}
	case sectionServices:
		return formatScope{section: sectionService, service: true}
	case sectionService:
		switch key {
		case "constructor":
			return formatScope{section: sectionConstructor, service: true}
		case "tags":
			return formatScope{section: sectionServiceTags, service: true}
		}
	case sectionTagDecls:
		return formatScope{section: sectionTagDecl}
	}
	return formatScope{section: sectionGeneric, service: s.service}
}

// item returns the scope of an item in a sequence of scope s.
func (s formatScope) item() formatScope {
	switch s.section {
	case sectionImports:
		return formatScope{section: sectionImport}
	case sectionServiceTags:
		return formatScope{section: sectionServiceTag, service: true}
	}
	return formatScope{section: sectionGeneric, service: s.service}
}

// order returns the entries of a mapping of scope s in the canonical order.
// Merge keys come first, then the keys of the schema in the order of the
// schema, then the other keys in the source order. A mapping outside the
// schema keeps the source order.
func (s formatScope) order(entries []*ast.MappingValueNode) []*ast.MappingValueNode {
	var keys []string
	switch s.section {
	case sectionRoot:
		keys = []string{"imports", "parameters", "tags", "services"}
	case sectionServices:
		keys = []string{"_default"}
	case sectionService:
		keys = []string{"alias", "decorates", "decoration_priority", "type", "constructor", "shared", "public", "autoconfigure", "tags"}
	case sectionConstructor:
		keys = []string{"func", "method", "args"}
	case sectionServiceTag:
		keys = []string{"name"}
	case sectionTagDecl:
		keys = []string{"element_type", "sort_by", "public", "autoconfigure"}
	case sectionImport:
		keys = []string{"path", "exclude"}
	default:
		return entries
	}

	rank := func(e *ast.MappingValueNode) int {
		if _, ok := e.Key.(*ast.MergeKeyNode); ok {
			return -1
		}
		if i := slices.Index(keys, keyString(e.Key)); i >= 0 {
			return i
		}
		return len(keys)
	}
	sorted := slices.Clone(entries)
	slices.SortStableFunc(sorted, func(a, b *ast.MappingValueNode) int {
		return cmp.Compare(rank(a), rank(b))
	})
	return sorted
}

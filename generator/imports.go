package generator

import (
	"fmt"
	"go/types"
	"sort"
	"strings"
)

type ImportManager struct {
	aliases       map[string]string
	reserved      map[string]string
	used          map[string]bool
	locals        map[string]string
	required      map[string]bool
	outputPkgPath string
}

func NewImportManager(outputPkgPath string, reservedAliases ...string) *ImportManager {
	m := &ImportManager{
		aliases:       map[string]string{},
		reserved:      map[string]string{},
		used:          map[string]bool{},
		locals:        map[string]string{},
		required:      map[string]bool{},
		outputPkgPath: outputPkgPath,
	}
	m.ReserveAliases(reservedAliases...)
	return m
}

// Require marks an import for use in the generated file.
func (m *ImportManager) Require(path string) {
	m.required[path] = true
}

// ReserveAliases marks aliases as used so they cannot be selected.
func (m *ImportManager) ReserveAliases(aliases ...string) {
	for _, alias := range aliases {
		if alias == "" {
			continue
		}
		m.used[alias] = true
	}
}

// Imports and generated variables share a set of names. Either one can
// occur first when the renderer visits a constructor.
func (m *ImportManager) reserveName(base string) string {
	name := base
	for i := 2; m.used[name]; i++ {
		name = fmt.Sprintf("%s%d", base, i)
	}
	m.used[name] = true
	return name
}

// ReserveImport selects a name for a package before other imports can
// claim it. Only a reference to the package adds it to the import block.
func (m *ImportManager) ReserveImport(path, name string) {
	if _, ok := m.aliases[path]; !ok {
		m.aliases[path] = m.reserveName(name)
	}
	m.reserved[path] = name
}

func (m *ImportManager) localName(base string) string {
	if name, ok := m.locals[base]; ok {
		return name
	}
	name := m.reserveName(base)
	m.locals[base] = name
	return name
}

func (m *ImportManager) qualifier(pkg *types.Package) string {
	if pkg.Path() == m.outputPkgPath {
		return ""
	}
	m.Require(pkg.Path())
	if alias, ok := m.aliases[pkg.Path()]; ok {
		return alias
	}
	base := pkg.Name()
	if base == "" {
		base = "pkg"
	}
	alias := m.reserveName(base)
	m.aliases[pkg.Path()] = alias
	return alias
}

// pkgAlias returns the name under which emitted code refers to a package that
// no type of the graph names, such as maps for maps.Collect. The name does not
// collide with the alias of another package.
func (m *ImportManager) pkgAlias(path, name string) string {
	return m.qualifier(types.NewPackage(path, name))
}

func (m *ImportManager) typeString(t types.Type) string {
	return types.TypeString(t, m.qualifier)
}

func (m *ImportManager) funcName(fn *types.Func) string {
	pkg := fn.Pkg()
	if pkg == nil {
		return fn.Name()
	}
	alias := m.qualifier(pkg)
	if alias == "" {
		return fn.Name()
	}
	return alias + "." + fn.Name()
}

// funcNameWithTypeArgs returns the function name with type arguments for generic functions.
func (m *ImportManager) funcNameWithTypeArgs(fn *types.Func, typeArgs []types.Type) string {
	name := m.funcName(fn)
	if len(typeArgs) == 0 {
		return name
	}

	// Build type arguments string
	typeArgStrs := make([]string, len(typeArgs))
	for i, t := range typeArgs {
		typeArgStrs[i] = m.typeString(t)
	}

	return name + "[" + strings.Join(typeArgStrs, ", ") + "]"
}

func (m *ImportManager) renderImports() string {
	var imports []string
	for path := range m.required {
		alias := m.aliases[path]
		if alias == "" || m.reserved[path] == alias {
			imports = append(imports, fmt.Sprintf("\t\"%s\"\n", path))
			continue
		}
		imports = append(imports, fmt.Sprintf("\t%s \"%s\"\n", alias, path))
	}
	sort.Strings(imports)
	if len(imports) == 0 {
		return ""
	}
	return "import (\n" + strings.Join(imports, "") + ")\n\n"
}

package pipeline

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

// outputPackage is the package that contains the generated file.
type outputPackage struct {
	file string
	name string
}

func (p outputPackage) appendNames(names []string, decl ast.Decl) []string {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		if d.Recv == nil {
			names = append(names, d.Name.Name)
		}
	case *ast.GenDecl:
		for _, spec := range d.Specs {
			switch s := spec.(type) {
			case *ast.TypeSpec:
				names = append(names, s.Name.Name)
			case *ast.ValueSpec:
				for _, id := range s.Names {
					names = append(names, id.Name)
				}
			}
		}
	}
	return names
}

// declaredNames returns the package-level names that the other files of the
// package declare. The generated file only avoids these names, so names from
// files that a build excludes are harmless.
func (p outputPackage) declaredNames() ([]string, error) {
	dir := filepath.Dir(p.file)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	fset := token.NewFileSet()
	var names []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || name == filepath.Base(p.file) || !strings.HasSuffix(name, ".go") {
			continue
		}
		source, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		// A syntax error must not stop the generation. The parser returns
		// the declarations that it can read.
		file, _ := parser.ParseFile(fset, name, source, parser.SkipObjectResolution)
		if file.Name.Name != p.name {
			continue
		}
		for _, decl := range file.Decls {
			names = p.appendNames(names, decl)
		}
	}
	return names, nil
}

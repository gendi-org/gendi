package pipeline

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestOutputPackageDeclaredNames(t *testing.T) {
	dir := t.TempDir()
	for name, source := range map[string]string{
		"broken.go": "package di\n\nfunc beforeError() {}\n\nfunc broken( {\n",
		"declarations.go": `package di

import model "example.com/model"

type local struct{ field model.ID }

const a, b = 1, 2

var first, second int

func constructor() { var inner int }

func (local) method() {}
`,
		"empty.go":         "",
		"external_test.go": "package di_test\n\ntype external int\n",
		"out.go":           "package di\n\ntype stale int\n",
		"tagged.go":        "//go:build extra\n\npackage di\n\ntype tagged int\n",
		"unit_test.go":     "package di\n\nvar testOnly int\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "directory.go"), 0o755); err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		name, file, pkg string
		want            []string
	}{
		{
			name: "package", file: "out.go", pkg: "di",
			want: []string{"beforeError", "local", "a", "b", "first", "second", "constructor", "tagged", "testOnly"},
		},
		{name: "external test package", file: "out_test.go", pkg: "di_test", want: []string{"external"}},
		{name: "new directory", file: "new/out.go", pkg: "di"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := outputPackage{file: filepath.Join(dir, tt.file), name: tt.pkg}.declaredNames()
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range tt.want {
				if !slices.Contains(got, name) {
					t.Errorf("name %q is missing in %v", name, got)
				}
			}
			for _, name := range []string{"model", "field", "inner", "method", "stale"} {
				if slices.Contains(got, name) {
					t.Errorf("unexpected name %q in %v", name, got)
				}
			}
			if tt.want == nil && got != nil {
				t.Errorf("names = %v, want none", got)
			}
		})
	}
}

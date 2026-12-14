package gomod

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A relative startDir walks the ancestors of its absolute location — the
// relative spelling alone would stop at the working directory. No t.Parallel
// — t.Chdir forbids it.
func TestFindModuleRootRelativeDir(t *testing.T) {
	moduleRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(moduleRoot, "go.mod"), []byte("module example.com/app\n"), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	sub := filepath.Join(moduleRoot, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	t.Chdir(sub)

	dir, modPath, found := FindModuleRoot(".")
	if !found {
		t.Fatal("expected module root to be found from a relative startDir")
	}
	if modPath != "example.com/app" {
		t.Fatalf("module path = %q, want %q", modPath, "example.com/app")
	}
	realWant, err := filepath.EvalSymlinks(moduleRoot)
	if err != nil {
		t.Fatalf("eval: %v", err)
	}
	realGot, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("eval: %v", err)
	}
	if realGot != realWant {
		t.Fatalf("module root = %q, want %q", dir, moduleRoot)
	}
}

func TestParseModulePath(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "module example.com/m\n", "example.com/m"},
		{"trailing comment", "module example.com/m // main module\n", "example.com/m"},
		{"quoted", "module \"example.com/m\"\n", "example.com/m"},
		{"backquoted", "module `example.com/m`\n", "example.com/m"},
		{"after go directive", "go 1.22\nmodule example.com/m\n", "example.com/m"},
		{"missing", "go 1.22\n", ""},
		{"commented out", "// module example.com/other\nmodule example.com/m\n", "example.com/m"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ParseModulePath([]byte(tt.in)); got != tt.want {
				t.Errorf("ParseModulePath(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// FindModuleDir tells a module that the go.mod graph does not have from a
// failure of the go command. No t.Parallel — t.Setenv forbids it.
func TestFindModuleDir(t *testing.T) {
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOFLAGS", "")

	write := func(t *testing.T, path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	tests := []struct {
		name       string
		goMod      string
		modulePath string
		// wantDir is relative to the temporary directory.
		wantDir     string
		wantUnknown bool
		wantErr     string
	}{
		{
			name:       "main module",
			goMod:      "module example.com/app\n",
			modulePath: "example.com/app",
			wantDir:    "app",
		},
		{
			name:       "replaced module",
			goMod:      "module example.com/app\n\nrequire example.com/dep v0.0.0\n\nreplace example.com/dep => ../dep\n",
			modulePath: "example.com/dep",
			wantDir:    "dep",
		},
		{
			name:        "module not in go.mod",
			goMod:       "module example.com/app\n",
			modulePath:  "example.com/other",
			wantUnknown: true,
		},
		{
			name:        "path inside a module of the graph",
			goMod:       "module example.com/app\n\nrequire example.com/dep v0.0.0\n\nreplace example.com/dep => ../dep\n",
			modulePath:  "example.com/dep/gendi.yaml",
			wantUnknown: true,
		},
		{
			name:       "module that the go command cannot download",
			goMod:      "module example.com/app\n\nrequire example.com/missing v1.0.0\n",
			modulePath: "example.com/missing",
			wantErr:    "module example.com/missing@v1.0.0: module lookup disabled by GOPROXY=off",
		},
		{
			name:       "go.mod that does not parse",
			goMod:      "module example.com/app\n\nrequire (\n",
			modulePath: "example.com/other",
			wantErr:    "errors parsing go.mod",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			write(t, filepath.Join(root, "app", "go.mod"), tt.goMod)
			write(t, filepath.Join(root, "dep", "go.mod"), "module example.com/dep\n")

			dir, err := NewLocator(filepath.Join(root, "app")).FindModuleDir(tt.modulePath)

			switch {
			case tt.wantUnknown:
				if !errors.Is(err, ErrUnknownModule) {
					t.Fatalf("err = %v, want ErrUnknownModule", err)
				}
			case tt.wantErr != "":
				if err == nil || errors.Is(err, ErrUnknownModule) || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want a failure that contains %q", err, tt.wantErr)
				}
			default:
				if err != nil {
					t.Fatalf("FindModuleDir: %v", err)
				}
				if want := filepath.Join(root, tt.wantDir); dir != want {
					t.Fatalf("dir = %q, want %q", dir, want)
				}
			}
		})
	}
}

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gendi-org/gendi/xmaps"
)

func TestFormat(t *testing.T) {
	const (
		messy = "services:\n  a:\n    public: true\n    constructor: {func: 'x.New'}\n"
		clean = "services:\n  a:\n    constructor:\n      func: \"x.New\"\n    public: true\n"
	)

	tests := []struct {
		name string
		cfg  FormatConfig
		// files maps a file name in the temp directory to its content.
		files map[string]string
		// args returns the paths to give to Format. When it is nil, the test
		// gives the files in the order of their names.
		args  func(dir string) []string
		stdin string
		// wantOut is the output. "{dir}" stands for the temp directory.
		wantOut string
		// wantFiles maps a file name to its content after the run. A file
		// that the map does not name must keep its content.
		wantFiles map[string]string
		wantErr   string
	}{
		{
			name:    "prints the formatted config",
			files:   map[string]string{"a.yaml": messy},
			wantOut: clean,
		},
		{
			name:    "prints a formatted config unchanged",
			files:   map[string]string{"a.yaml": clean},
			wantOut: clean,
		},
		{
			name:    "lists only the files that change",
			cfg:     FormatConfig{List: true},
			files:   map[string]string{"a.yaml": messy, "b.yaml": clean},
			wantOut: "{dir}/a.yaml\n",
		},
		{
			name:      "writes only the files that change",
			cfg:       FormatConfig{Write: true},
			files:     map[string]string{"a.yaml": messy, "b.yaml": clean},
			wantFiles: map[string]string{"a.yaml": clean},
		},
		{
			name:  "prints a diff",
			cfg:   FormatConfig{Diff: true},
			files: map[string]string{"a.yaml": messy, "b.yaml": clean},
			wantOut: "--- {dir}/a.yaml.orig\n+++ {dir}/a.yaml\n@@ -1,4 +1,5 @@\n services:\n   a:\n" +
				"+    constructor:\n+      func: \"x.New\"\n" +
				"     public: true\n-    constructor: {func: 'x.New'}\n",
		},
		{
			name:    "formats the standard input",
			stdin:   messy,
			wantOut: clean,
		},
		{
			name:    "lists the standard input by its name",
			cfg:     FormatConfig{List: true},
			stdin:   messy,
			wantOut: "<standard input>\n",
		},
		{
			name:    "rejects -w with the standard input",
			cfg:     FormatConfig{Write: true},
			stdin:   messy,
			wantErr: "cannot use -w with the standard input",
		},
		{
			name:    "rejects a directory",
			files:   map[string]string{"configs/a.yaml": clean},
			args:    func(dir string) []string { return []string{filepath.Join(dir, "configs")} },
			wantErr: "is a directory",
		},
		{
			name:    "reports a missing file",
			args:    func(dir string) []string { return []string{filepath.Join(dir, "missing.yaml")} },
			wantErr: "no such file or directory",
		},
		{
			name:    "stops at a file with a syntax error and changes no file",
			cfg:     FormatConfig{Write: true},
			files:   map[string]string{"a.yaml": "services:\n  a: b: c\n", "b.yaml": messy},
			wantErr: "mapping value is not allowed in this context",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			var args []string
			for _, name := range xmaps.OrderedKeys(tt.files) {
				path := filepath.Join(dir, name)
				writeFile(t, path, tt.files[name])
				args = append(args, path)
			}
			if tt.args != nil {
				args = tt.args(dir)
			}

			var out strings.Builder
			err := Format(tt.cfg, args, strings.NewReader(tt.stdin), &out)

			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Format() error = %v, want it to contain %q", err, tt.wantErr)
				}
			} else if err != nil {
				t.Fatalf("Format() error = %v", err)
			}

			if want := strings.ReplaceAll(tt.wantOut, "{dir}", dir); out.String() != want {
				t.Errorf("output =\n%s\nwant:\n%s", out.String(), want)
			}
			for _, name := range xmaps.OrderedKeys(tt.files) {
				want, changed := tt.wantFiles[name]
				if !changed {
					want = tt.files[name]
				}
				got, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				if string(got) != want {
					t.Errorf("file %s =\n%s\nwant:\n%s", name, got, want)
				}
			}
		})
	}
}

func TestFormat_Write(t *testing.T) {
	const (
		src  = "services:\n  a: '@b'\n"
		want = "services:\n  a: \"@b\"\n"
	)

	tests := []struct {
		name string
		// setup writes the config. It returns the path to give to Format and
		// the path of the file that must change.
		setup       func(t *testing.T, dir string) (arg, target string)
		wantMode    os.FileMode
		wantSymlink bool
	}{
		{
			name: "keeps the mode of the file",
			setup: func(t *testing.T, dir string) (string, string) {
				path := filepath.Join(dir, "gendi.yaml")
				writeFile(t, path, src)
				if err := os.Chmod(path, 0o600); err != nil {
					t.Fatal(err)
				}
				return path, path
			},
			wantMode: 0o600,
		},
		{
			name: "writes through a symlink",
			setup: func(t *testing.T, dir string) (string, string) {
				target := filepath.Join(dir, "real.yaml")
				writeFile(t, target, src)
				if err := os.Chmod(target, 0o640); err != nil {
					t.Fatal(err)
				}
				link := filepath.Join(dir, "gendi.yaml")
				if err := os.Symlink(target, link); err != nil {
					t.Fatal(err)
				}
				return link, target
			},
			wantMode:    0o640,
			wantSymlink: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			arg, target := tt.setup(t, t.TempDir())

			if err := Format(FormatConfig{Write: true}, []string{arg}, strings.NewReader(""), &strings.Builder{}); err != nil {
				t.Fatalf("Format() error = %v", err)
			}

			fi, err := os.Lstat(arg)
			if err != nil {
				t.Fatal(err)
			}
			if isLink := fi.Mode()&os.ModeSymlink != 0; isLink != tt.wantSymlink {
				t.Errorf("%s is a symlink: %v, want %v", arg, isLink, tt.wantSymlink)
			}
			fi, err = os.Stat(target)
			if err != nil {
				t.Fatal(err)
			}
			if fi.Mode().Perm() != tt.wantMode {
				t.Errorf("mode of %s = %v, want %v", target, fi.Mode().Perm(), tt.wantMode)
			}
			got, err := os.ReadFile(target)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != want {
				t.Errorf("%s = %q, want %q", target, got, want)
			}
		})
	}
}

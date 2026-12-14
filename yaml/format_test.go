package yaml

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gendi-org/gendi/srcloc"
)

func TestFormat(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "sections in canonical order with one blank line between",
			src: `
services:
  a: "@b"
tags:
  handler: {}


parameters:
  p: 1
imports:
  - "x.yaml"
`,
			want: `
imports:
  - "x.yaml"

parameters:
  p: 1

tags:
  handler: {}

services:
  a: "@b"
`,
		},
		{
			name: "fields of a service in canonical order",
			src: `
services:
  d:
    tags: ["t"]
    public: true
    constructor:
      args: ["@.inner"]
      func: "x.NewD"
    decoration_priority: 5
    decorates: "base"
  a:
    public: true
    alias: "b"
`,
			want: `
services:
  d:
    decorates: "base"
    decoration_priority: 5
    constructor:
      func: "x.NewD"
      args:
        - "@.inner"
    public: true
    tags:
      - "t"

  a:
    alias: "b"
    public: true
`,
		},
		{
			name: "_default goes first and the other services keep their order",
			src: `
services:
  z:
    constructor:
      func: "x.NewZ"
  _default:
    public: false
  a:
    constructor:
      func: "x.NewA"
`,
			want: `
services:
  _default:
    public: false

  z:
    constructor:
      func: "x.NewZ"

  a:
    constructor:
      func: "x.NewA"
`,
		},
		{
			name: "strings get double quotes and other scalars keep their text",
			src: `
parameters:
  plain: 30s
  single: 'it''s'
  number_as_string: "123"
  number: 0x10
  float: 1.5
  flag: true
  nothing: ~
  escaped: "tab\there"
`,
			want: `
parameters:
  plain: "30s"
  single: "it's"
  number_as_string: "123"
  number: 0x10
  float: 1.5
  flag: true
  nothing: ~
  escaped: "tab\there"
`,
		},
		{
			name: "flow collections become blocks and empty ones stay",
			src: `
services:
  a:
    constructor: {func: "x.New", args: [1, '@b']}
    tags: []
  b:
    constructor:
      func: "x.NewB"
      args: []
`,
			want: `
services:
  a:
    constructor:
      func: "x.New"
      args:
        - 1
        - "@b"
    tags: []

  b:
    constructor:
      func: "x.NewB"
      args: []
`,
		},
		{
			name: "each tag of a service on one line",
			src: `
services:
  a:
    constructor:
      func: "x.New"
    tags:
      - name: route
        path: /users
        priority: 10
      - {priority: 1, name: "mw"}
      - name: plain
      - "short"
  b:
    constructor:
      func: "x.NewB"
    tags: [one, {name: two, id: 2}]
`,
			want: `
services:
  a:
    constructor:
      func: "x.New"
    tags:
      - { name: "route", path: "/users", priority: 10 }
      - { name: "mw", priority: 1 }
      - "plain"
      - "short"

  b:
    constructor:
      func: "x.NewB"
    tags:
      - "one"
      - { name: "two", id: 2 }
`,
		},
		{
			name: "a tag attribute that is a collection stays on the line of the tag",
			src: `
services:
  a:
    constructor:
      func: "x.New"
    tags:
      - name: route
        methods:
          - GET
          - POST
`,
			want: `
services:
  a:
    constructor:
      func: "x.New"
    tags:
      - { name: "route", methods: ["GET", "POST"] }
`,
		},
		{
			name: "a tag attribute that is a mapping gets spaces inside its braces",
			src: `
services:
  a:
    constructor:
      func: "x.New"
    tags:
      - name: route
        options: {timeout: 5}
        empty: {}
`,
			want: `
services:
  a:
    constructor:
      func: "x.New"
    tags:
      - { name: "route", options: { timeout: 5 }, empty: {} }
`,
		},
		{
			name: "a banner keeps its blank line and stays above its service",
			src: `
services:
  # ==========
  # HTTP
  # ==========

  # The client.
  http.client:
    constructor:
      func: "x.NewClient"
  http.server:
    constructor:
      func: "x.NewServer"
`,
			want: `
services:
  # ==========
  # HTTP
  # ==========

  # The client.
  http.client:
    constructor:
      func: "x.NewClient"

  http.server:
    constructor:
      func: "x.NewServer"
`,
		},
		{
			name: "the header of the file stays at the top when the sections move",
			src: `
# Header of the file.

# About services.
services:
  a: "@b"
parameters:
  # About p.
  p: 1
`,
			want: `
# Header of the file.

parameters:
  # About p.
  p: 1

# About services.
services:
  a: "@b"
`,
		},
		{
			name: "a comment above a field moves with the field",
			src: `
services:
  a:
    # Visible to the application.
    public: true
    # Builds a.
    constructor:
      func: "x.New"
`,
			want: `
services:
  a:
    # Builds a.
    constructor:
      func: "x.New"
    # Visible to the application.
    public: true
`,
		},
		{
			name: "trailing comments get two spaces before them",
			src: `
parameters:
  level: 0 # info
services:
  a:
    constructor:   # the constructor
      func: "x.New"
      args:
        - "@b"      # dependency
`,
			want: `
parameters:
  level: 0  # info

services:
  a:
    constructor:  # the constructor
      func: "x.New"
      args:
        - "@b"  # dependency
`,
		},
		{
			name: "comments inside a tag go above its line",
			src: `
services:
  a:
    constructor:
      func: "x.New"
    tags:
      - name: route  # the route
        # Runs first.
        priority: 1  # highest
`,
			want: `
services:
  a:
    constructor:
      func: "x.New"
    tags:
      # Runs first.
      # highest
      - { name: "route", priority: 1 }  # the route
`,
		},
		{
			name: "comments at the end of the file stay at the end",
			src: `
services:
  a: "@b"
parameters:
  p: 1

# End of the file.
`,
			want: `
parameters:
  p: 1

services:
  a: "@b"

# End of the file.
`,
		},
		{
			name: "blank lines inside a service go away and others stay",
			src: `
parameters:
  http.timeout: "30s"
  http.retries: 3


  db.dsn: "postgres://"
services:
  a:
    constructor:

      func: "x.New"

    public: true
`,
			want: `
parameters:
  http.timeout: "30s"
  http.retries: 3

  db.dsn: "postgres://"

services:
  a:
    constructor:
      func: "x.New"
    public: true
`,
		},
		{
			name: "unknown keys go last in the source order",
			src: `
services:
  a:
    zeta: 1
    constructor:
      func: "x.New"
    alpha: 2
`,
			want: `
services:
  a:
    constructor:
      func: "x.New"
    zeta: 1
    alpha: 2
`,
		},
		{
			name: "fields of an import and of a tag declaration in canonical order",
			src: `
imports:
  - exclude: ['./test_*.yaml']
    path: ./*.yaml
  - "other.yaml"
tags:
  handler:
    autoconfigure: true
    sort_by: priority
    element_type: "x.Handler"
`,
			want: `
imports:
  - path: "./*.yaml"
    exclude:
      - "./test_*.yaml"
  - "other.yaml"

tags:
  handler:
    element_type: "x.Handler"
    sort_by: "priority"
    autoconfigure: true
`,
		},
		{
			name: "anchors, aliases and merge keys stay",
			src: `
services:
  base: &base
    public: true
    constructor:
      func: "x.New"
  copy:
    shared: false
    <<: *base
`,
			want: `
services:
  base: &base
    constructor:
      func: "x.New"
    public: true

  copy:
    <<: *base
    shared: false
`,
		},
		{
			name: "a block scalar gets the new indent",
			src: `
parameters:
    banner: |
        line one
          indented
        line three
    folded: >-
        folded
        text
`,
			want: `
parameters:
  banner: |
    line one
      indented
    line three
  folded: >-
    folded
    text
`,
		},
		{
			name: "a quoted key gets double quotes and a plain key stays plain",
			src: `
parameters:
  'quoted.key': 1
  plain.key: 2
`,
			want: `
parameters:
  "quoted.key": 1
  plain.key: 2
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := strings.TrimPrefix(tt.src, "\n")
			want := strings.TrimPrefix(tt.want, "\n")

			got, err := Format("gendi.yaml", []byte(src))
			if err != nil {
				t.Fatalf("Format() error = %v", err)
			}
			if string(got) != want {
				t.Errorf("Format() =\n%s\nwant:\n%s", got, want)
			}

			again, err := Format("gendi.yaml", got)
			if err != nil {
				t.Fatalf("Format() of the result: error = %v", err)
			}
			if string(again) != string(got) {
				t.Errorf("Format() is not idempotent, the second run gives:\n%s", again)
			}
		})
	}
}

func TestFormat_NoContent(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{name: "empty file", src: ""},
		{name: "only comments", src: "# Nothing here yet.\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Format("gendi.yaml", []byte(tt.src))
			if err != nil {
				t.Fatalf("Format() error = %v", err)
			}
			if string(got) != tt.src {
				t.Errorf("Format() = %q, want the source %q", got, tt.src)
			}
		})
	}
}

func TestFormat_Errors(t *testing.T) {
	tests := []struct {
		name string
		src  string
		// wantErr is a part of the error, "" when Format must succeed.
		wantErr string
		// wantLine is the line of the error location, 0 for an error
		// without a location.
		wantLine int
	}{
		{
			name:     "syntax error",
			src:      "services:\n  a: b: c\n",
			wantErr:  "mapping value is not allowed in this context",
			wantLine: 2,
		},
		{
			name:     "two documents",
			src:      "services: {}\n---\nparameters: {}\n",
			wantErr:  "config has more than one YAML document",
			wantLine: 3,
		},
		{
			name:     "root is a sequence",
			src:      "- a\n- b\n",
			wantErr:  "the root of a config must be a mapping",
			wantLine: 1,
		},
		{
			name:     "the canonical layout puts an alias above its anchor",
			src:      "services:\n  a: &a {constructor: {func: x.New}}\nparameters:\n  p: *a\n",
			wantErr:  `the canonical layout puts alias "a" above its anchor`,
			wantLine: 4,
		},
		{
			name: "an alias below its anchor in the canonical layout",
			src:  "parameters:\n  p: &a 1\nservices:\n  a:\n    constructor:\n      func: x.New\n      args: [*a]\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Format("gendi.yaml", []byte(tt.src))
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Format() error = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Format() error = %v, want it to contain %q", err, tt.wantErr)
			}
			if tt.wantLine == 0 {
				return
			}
			se, ok := errors.AsType[*srcloc.Error](err)
			if !ok || se.Loc == nil {
				t.Fatalf("Format() error = %v, want a source location", err)
			}
			if se.Loc.Line != tt.wantLine || se.Loc.File != "gendi.yaml" {
				t.Errorf("error location = %s, want gendi.yaml:%d", se.Loc, tt.wantLine)
			}
		})
	}
}

// TestFormat_RepositoryConfigs formats each config of the repository. The
// configs use many forms of the syntax, so the check that Format does on its
// result runs on all these forms.
func TestFormat_RepositoryConfigs(t *testing.T) {
	// The loader tests need this file to have a syntax error.
	skip := map[string]bool{
		filepath.Join("testdata", "import_invalid_yaml", "invalid.yaml"): true,
	}

	var files []string
	for _, root := range []string{"testdata", "../integration/testdata", "../pipeline/testdata", "../stdlib"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && filepath.Ext(path) == ".yaml" && !skip[path] {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(files) < 50 {
		t.Fatalf("found %d config files, want 50 or more: the walk misses the configs", len(files))
	}

	for _, path := range files {
		t.Run(path, func(t *testing.T) {
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			got, err := Format(path, src)
			if err != nil {
				t.Fatalf("Format() error = %v", err)
			}
			again, err := Format(path, got)
			if err != nil {
				t.Fatalf("Format() of the result: error = %v", err)
			}
			if string(again) != string(got) {
				t.Errorf("Format() is not idempotent:\n%s\nsecond run:\n%s", got, again)
			}
		})
	}
}

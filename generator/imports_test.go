package generator

import (
	"bytes"
	"go/types"
	"strings"
	"testing"

	di "github.com/gendi-org/gendi"
)

func TestContainerImportNames(t *testing.T) {
	for _, tt := range []struct {
		pkg           string
		variableFirst bool
		wantImport    string
		wantVariable  string
	}{
		{"c", false, "c2", "arg0_seq_id"},
		{"err", false, "err2", "arg0_seq_id"},
		{"zero", false, "zero2", "arg0_seq_id"},
		{"int", false, "int2", "arg0_seq_id"},
		{"init", false, "init2", "arg0_seq_id"},
		{"arg0_seq_id", false, "arg0_seq_id", "arg0_seq_id2"},
		{"arg0_seq_id", true, "arg0_seq_id2", "arg0_seq_id"},
	} {
		t.Run(tt.wantImport, func(t *testing.T) {
			im := NewImportManager("example.com/di")
			ig := NewIdentGenerator()
			r := NewContainerRenderer(im, ig, NewGetterRegistry(ig), NewInlinerComposite(), "Container")
			if err := r.Render(di.NewConfig(), &GenContext{}, &bytes.Buffer{}); err != nil {
				t.Fatal(err)
			}
			if tt.variableFirst {
				r.variable("arg0_seq", "id")
			}
			pkg := types.NewPackage("example.com/lib", tt.pkg)
			for range 2 {
				if got := im.qualifier(pkg); got != tt.wantImport {
					t.Errorf("import = %q, want %q", got, tt.wantImport)
				}
				if got := r.variable("arg0_seq", "id"); got != tt.wantVariable {
					t.Errorf("variable = %q, want %q", got, tt.wantVariable)
				}
			}
		})
	}
}

func TestRenderImportsReservedPathIsNotDuplicated(t *testing.T) {
	m := NewImportManager("example.com/output")
	m.ReserveImport("sync", "sync")
	m.Require("sync")

	// A constructor signature referencing stdlib sync resolves it through
	// the qualifier; the reserved alias must be reused, not sync2.
	syncPkg := types.NewPackage("sync", "sync")
	if got := m.qualifier(syncPkg); got != "sync" {
		t.Fatalf("qualifier(sync) = %q, want %q", got, "sync")
	}

	rendered := m.renderImports()
	if got := strings.Count(rendered, "\"sync\""); got != 1 {
		t.Fatalf("import path \"sync\" rendered %d times, want 1:\n%s", got, rendered)
	}
	if strings.Contains(rendered, "sync2") {
		t.Fatalf("reserved package must not get a numbered alias:\n%s", rendered)
	}
	if strings.Contains(rendered, "sync \"sync\"") {
		t.Fatalf("reserved import must render without redundant alias:\n%s", rendered)
	}
}

func TestRenderImportsUserPackageNamedSyncGetsNumberedAlias(t *testing.T) {
	m := NewImportManager("example.com/output")
	m.ReserveImport("sync", "sync")
	m.Require("sync")

	userSync := types.NewPackage("example.com/app/sync", "sync")
	if got := m.qualifier(userSync); got != "sync2" {
		t.Fatalf("qualifier(user sync) = %q, want %q", got, "sync2")
	}

	rendered := m.renderImports()
	if !strings.Contains(rendered, "\t\"sync\"\n") {
		t.Fatalf("required stdlib sync import missing:\n%s", rendered)
	}
	if !strings.Contains(rendered, "sync2 \"example.com/app/sync\"") {
		t.Fatalf("user package must keep its numbered alias:\n%s", rendered)
	}
}

func TestRenderImportsRequiredSkippedWhenAlreadyReservedAndQualified(t *testing.T) {
	m := NewImportManager("example.com/output")
	m.ReserveImport("fmt", "fmt")

	fmtPkg := types.NewPackage("fmt", "fmt")
	if got := m.qualifier(fmtPkg); got != "fmt" {
		t.Fatalf("qualifier(fmt) = %q, want %q", got, "fmt")
	}
	m.Require("fmt")

	rendered := m.renderImports()
	if got := strings.Count(rendered, "\"fmt\""); got != 1 {
		t.Fatalf("import path \"fmt\" rendered %d times, want 1:\n%s", got, rendered)
	}
}

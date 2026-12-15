package integration

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	di "github.com/gendi-org/gendi"
	"github.com/gendi-org/gendi/modules/zap"
	"github.com/gendi-org/gendi/pipeline"
	"github.com/gendi-org/gendi/stdlib"
	"github.com/gendi-org/gendi/yaml"
)

// TestApplyPassesEndToEnd generates, compiles and runs a container built with
// compiler passes applied, verifying the passes take effect at runtime.
func TestApplyPassesEndToEnd(t *testing.T) {
	tests := []struct {
		name    string
		testDir string
		passes  []di.Pass
		want    string
	}{
		{
			name:    "slog and expose-all",
			testDir: "testdata/passes_slog_expose",
			passes:  []di.Pass{stdlib.NewSLogPass(), &di.ExposeAllPass{}},
			want:    "worker\n",
		},
		{
			name:    "zap",
			testDir: "testdata/passes_zap",
			passes:  []di.Pass{zap.NewNamedLoggerPass()},
			want:    "worker\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := prepareTestDir(t, tt.testDir)
			configPath := filepath.Join(tmpDir, "gendi.yaml")

			cfg, err := yaml.LoadConfig(configPath, tmpDir, tmpDir)
			if err != nil {
				t.Fatalf("failed to load config: %v", err)
			}

			cfg, err = di.ApplyPasses(cfg, tt.passes)
			if err != nil {
				t.Fatalf("failed to apply passes: %v", err)
			}

			opts := pipeline.Options{Out: tmpDir, Package: "main", ModulePath: "test", ModuleRoot: tmpDir}
			if err := opts.Finalize(); err != nil {
				t.Fatalf("failed to finalize options: %v", err)
			}

			code, err := pipeline.Emit(cfg, opts)
			if err != nil {
				t.Fatalf("failed to generate code: %v", err)
			}

			if err := os.WriteFile(filepath.Join(tmpDir, "container_gen.go"), code, 0644); err != nil {
				t.Fatalf("failed to write container: %v", err)
			}
			if err := prepareMainGo(tt.testDir, tmpDir); err != nil {
				t.Fatalf("failed to write main.go: %v", err)
			}

			compileCmd := exec.Command("go", "build", "-buildvcs=false", "-o", "gendi_fixture_bin")
			compileCmd.Dir = tmpDir
			if out, err := compileCmd.CombinedOutput(); err != nil {
				t.Fatalf("compilation failed: %v\nOutput:\n%s\n\nGenerated container:\n%s", err, out, code)
			}

			runCmd := exec.Command(filepath.Join(tmpDir, "gendi_fixture_bin"))
			runCmd.Dir = tmpDir
			var stdout, stderr bytes.Buffer
			runCmd.Stdout, runCmd.Stderr = &stdout, &stderr
			if err := runCmd.Run(); err != nil {
				t.Fatalf("runtime failed: %v\nStdout:\n%s\nStderr:\n%s", err, stdout.String(), stderr.String())
			}

			if got := stdout.String(); got != tt.want {
				t.Errorf("output mismatch:\nExpected: %q\nActual:   %q", tt.want, got)
			}
		})
	}
}

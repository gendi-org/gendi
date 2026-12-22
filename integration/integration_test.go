package integration

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gendi-org/gendi/pipeline"
	"github.com/gendi-org/gendi/yaml"
)

// runEmbeddedTest generates, compiles and runs a fixture under testdata.
//
// wantGenErr is a substring the generation error must contain. The test
// asserts on the message, so an unrelated generation failure does not pass as
// the intended one.
func runEmbeddedTest(t *testing.T, testName string, expectedOutput string, wantGenErr string) {
	testDir := fmt.Sprintf("testdata/%s", testName)
	// Create a temporary directory for test
	tmpDir := prepareTestDir(t, testDir)
	configPath := filepath.Join(tmpDir, "gendi.yaml")

	// Load and parse config
	cfg, err := yaml.LoadConfig(configPath, tmpDir, tmpDir)
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	// Emit container code
	opts := pipeline.Options{
		Out:        tmpDir,
		Package:    "main",
		ModulePath: "test",
		ModuleRoot: tmpDir,
	}
	if err := opts.Finalize(); err != nil {
		t.Fatalf("failed to finalize options: %v", err)
	}

	code, err := pipeline.Emit(cfg, opts)
	if err != nil {
		if wantGenErr != "" {
			if !strings.Contains(err.Error(), wantGenErr) {
				t.Fatalf("generation failed with the wrong error:\nhave: %v\nwant substring: %q", err, wantGenErr)
			}
			return
		}
		t.Fatalf("failed to generate code: %v", err)
	}
	if wantGenErr != "" {
		t.Fatalf("expected generation error %q, but generation succeeded", wantGenErr)
	}

	// Write the generated container as the CLI writes it. Do not run
	// goimports on it: goimports repairs a wrong import, and the test then
	// compiles a file that the user never gets.
	containerPath := filepath.Join(tmpDir, "container_gen.go")
	if err := os.WriteFile(containerPath, code, 0644); err != nil {
		t.Fatalf("failed to write container: %v", err)
	}

	// Write main.go AFTER container generation (so NewContainer is defined)
	if err := prepareMainGo(testDir, tmpDir); err != nil {
		t.Fatalf("failed to write main.go: %v", err)
	}

	// Compile the code
	compileCmd := exec.Command("go", "build", "-buildvcs=false", "-o", "gendi_fixture_bin")
	compileCmd.Dir = tmpDir
	compileOutput, err := compileCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("compilation failed: %v\nOutput:\n%s\n\nGenerated container:\n%s",
			err, compileOutput, string(code))
	}

	// Run the binary
	runCmd := exec.Command(filepath.Join(tmpDir, "gendi_fixture_bin"))
	runCmd.Dir = tmpDir
	var stdout, stderr bytes.Buffer
	runCmd.Stdout = &stdout
	runCmd.Stderr = &stderr

	err = runCmd.Run()
	if err != nil {
		t.Fatalf("runtime failed: %v\nStdout:\n%s\nStderr:\n%s",
			err, stdout.String(), stderr.String())
	}

	// Verify output
	actualOutput := stdout.String()
	if actualOutput != expectedOutput {
		t.Errorf("output mismatch:\nExpected:\n%q\nActual:\n%q",
			expectedOutput, actualOutput)
	}
}

// TestWorkflow tests the complete workflow using test files from testdata
func TestWorkflow(t *testing.T) {
	tests := []struct {
		name           string
		expectedOutput string
		wantGenErr     string
	}{
		// Basic tests
		{
			name:           "name_conflicts",
			expectedOutput: "0\n",
		},
		{
			name:           "basic_service",
			expectedOutput: "Hello, World!\n",
		},
		{
			name:           "constructor_args_sequence",
			expectedOutput: "hello\n",
		},
		{
			name:           "service_dependency",
			expectedOutput: "[LOG] Service running\n",
		},
		{
			name:           "named_slice_service",
			expectedOutput: "shared=true plain=plain nil=true boxed=test\n",
		},
		{
			name:           "shared_value_service",
			expectedOutput: "id1=1 id2=1 builds=1\n",
		},
		{
			name:           "tagged_injection",
			expectedOutput: "B\nA\n",
		},
		{
			name:           "decorator",
			expectedOutput: "decorated(base)\n",
		},
		{
			name:           "method_constructor",
			expectedOutput: "test-product\n",
		},
		{
			name:           "multi_file_imports",
			expectedOutput: "TestApp: 2 handlers\napi\nhome\n",
		},
		{
			name:           "import_with_exclusions",
			expectedOutput: "service banner is: prod\n",
		},
		{
			name:           "parameter_overrides",
			expectedOutput: "Hello from production\n",
		},
		{
			name:           "parameter_contextual",
			expectedOutput: "42 42\n",
		},
		{
			name:           "decorator_chain",
			expectedOutput: "cache(metrics(log(base)))\n",
		},
		{
			// A tag on the base moves to the decorator. A tag of the same
			// name on the decorator replaces it, so the decorated service
			// is one element of the collection.
			name:           "decorator_tagged",
			expectedOutput: "metrics(orders)\nlogging(users)\n",
		},
		{
			// The example of site/content/docs/configuration/decorators.md
			// ("Tags in a chain"). Keep the page and this output in step.
			name: "decorator_chain_tagged",
			expectedOutput: "!tagged:handler    orders, logging(cache(users))\n" +
				"!tagged:auditable  logging(cache(users))\n" +
				"!tagged:clearable  cache(users)\n" +
				"@users             logging(cache(users))\n" +
				"@orders.api        tracing(orders)\n" +
				"@orders            orders\n",
		},
		{
			name:           "spread_variadic",
			expectedOutput: "B\nA\n[]string{\"a\", \"b\"}\n[]string{}\nB\nA\n",
		},
		{
			name:           "spread_implicit_tag",
			expectedOutput: "\"\"\n",
		},
		{
			name:           "complex_tagged_injection",
			expectedOutput: "Middleware chain (3):\n- auth\n- metrics\n- logging\nPublic getter:\n- auth: auth\n- middleware.metrics: metrics\n- middleware.logging: logging\n",
		},
		{
			name: "keyed_tagged_injection",
			expectedOutput: "map:\n- /users: users\n- handler.health: logged health\n- handler.orders: orders\n" +
				"seq:\n- /users: users\n- handler.orders: orders\n- handler.health: logged health\n" +
				"seq:\n- /users: users\n- handler.orders: orders\n- handler.health: logged health\n",
		},
		{
			name:           "tag_type_inference",
			expectedOutput: "1 1 lib.List\n1 1 []int\n2\n2\n2\n3\n",
		},
		{
			name: "tagged_private_types",
			expectedOutput: "list: item, orders, users, users\n" +
				"routes:\n- adapter: item\n- orders: orders\n- /members: users\n- /users: users\n" +
				"map:\n- /members: users\n- /users: users\n- adapter: item\n- orders: orders\n",
		},
		{
			name:           "generic_channel",
			expectedOutput: "start\nprocess\nend\nProcessed 3 events\n",
		},
		{
			name:           "go_ref",
			expectedOutput: "hello from go ref\n",
		},
		{
			name:           "field_access",
			expectedOutput: "host=localhost dsn=postgres://localhost/mydb\n",
		},
		{
			name:           "field_access_go_ref",
			expectedOutput: "host=localhost dsn=postgres://localhost/defaults\n",
		},
		{
			name: "stdlib_services",
			expectedOutput: "http client timeout: 30s\n" +
				"pooled client timeout: 30s\n" +
				"pooled transport set: true\n" +
				"logger ready: true\n" +
				"json handler ready: true\n",
		},
		{
			name:           "docs_tour",
			expectedOutput: docsTourOutput,
		},
		{
			// Both services normalize to the getter getFooBar, so the
			// generator must reject the pair rather than emit two methods of
			// the same name.
			name:       "ident_collision",
			wantGenErr: `service identifiers "foo-bar" and "foo.bar" normalize to the same container method "getFooBar"`,
		},
		{
			// A sort_by value that is not an integer must fail with the
			// location of the tag, not sort the service as 0.
			name:       "sort_by_not_integer",
			wantGenErr: `gendi.yaml:18:13: service "high": tag "handler": sort_by attribute "priority": "first" is not an integer`,
		},
		{
			// A package that does not exist must fail with the location of
			// the argument that references it, not with "-:".
			name:       "unknown_package",
			wantGenErr: `gendi.yaml:6:11: service "greeter" arg[0]: load package example.com/nope: no required module provides package example.com/nope`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			runEmbeddedTest(t, tt.name, tt.expectedOutput, tt.wantGenErr)
		})
	}
}

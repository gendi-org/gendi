package integration

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	di "github.com/gendi-org/gendi"
	"github.com/gendi-org/gendi/pipeline"
	"github.com/gendi-org/gendi/srcloc"
	"github.com/gendi-org/gendi/yaml"
)

func testEmitOptions(t *testing.T, buildTags string) pipeline.Options {
	t.Helper()
	opts := pipeline.Options{Out: ".", Package: "di", BuildTags: buildTags}
	if err := opts.Finalize(); err != nil {
		t.Fatalf("finalize options: %v", err)
	}

	return opts
}

func generate(t *testing.T, cfg *di.Config) string {
	t.Helper()

	code, err := pipeline.Emit(cfg, testEmitOptions(t, ""))
	if err != nil {
		t.Fatalf("emit failed: %v", err)
	}

	return string(code)
}

func generateErr(t *testing.T, cfg *di.Config) error {
	t.Helper()

	_, err := pipeline.Emit(cfg, testEmitOptions(t, ""))
	return err
}

func assertCodegen(t *testing.T, cfg *di.Config, wantContains, wantNotContains, wantErrContains []string) {
	t.Helper()

	if (len(wantContains) == 0 && len(wantNotContains) == 0) == (len(wantErrContains) == 0) {
		t.Fatal("exactly one codegen expectation must be configured")
	}

	if len(wantErrContains) != 0 {
		err := generateErr(t, cfg)
		if err == nil {
			t.Fatal("expected generation error")
		}
		for _, want := range wantErrContains {
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("expected error containing %q, got %v", want, err)
			}
		}
		return
	}

	out := generate(t, cfg)
	for _, want := range wantContains {
		if !strings.Contains(out, want) {
			t.Fatalf("expected generated code containing %q, got:\n%s", want, out)
		}
	}
	for _, unwanted := range wantNotContains {
		if strings.Contains(out, unwanted) {
			t.Fatalf("expected generated code not to contain %q, got:\n%s", unwanted, out)
		}
	}
}

func TestReachabilityFromPublicRoots(t *testing.T) {
	const appPkg = "github.com/gendi-org/gendi/generator/testdata/app"

	for _, tt := range []struct {
		name            string
		cfg             *di.Config
		wantContains    []string
		wantNotContains []string
		wantErrContains []string
	}{
		{
			name: "no public roots",
			cfg: &di.Config{
				Services: map[string]di.Service{
					"a": {Constructor: di.Constructor{Func: appPkg + ".NewA"}},
				},
			},
			wantErrContains: []string{"at least one public service or tag"},
		},
		{
			name: "public service",
			cfg: &di.Config{
				Services: map[string]di.Service{
					"a": {Constructor: di.Constructor{Func: appPkg + ".NewA"}},
					"b": {
						Constructor: di.Constructor{
							Func: appPkg + ".NewB",
							Args: []di.Argument{{Kind: di.ArgServiceRef, Value: "a"}},
						},
						Public: true,
					},
					"unused": {Constructor: di.Constructor{Func: appPkg + ".NewC"}},
				},
			},
			wantContains:    []string{"GetB", "getA"},
			wantNotContains: []string{"GetA", "buildUnused", "getUnused", "GetUnused", "svc_unused"},
		},
		{
			name: "public tag",
			cfg: &di.Config{
				Tags: map[string]di.Tag{
					"svc.tag": {ElementType: appPkg + ".Service", Public: true},
				},
				Services: map[string]di.Service{
					"base": {
						Constructor: di.Constructor{Func: appPkg + ".NewServiceBase"},
						Tags:        []di.ServiceTag{{Name: "svc.tag"}},
					},
				},
			},
			wantContains: []string{
				"func (c *Container) GetTaggedWithSvcTag() (iter.Seq2[string, app.Service], error)",
				"getTaggedWithSvcTag",
				"getBase",
				"return func(yield func(string, app.Service) bool) {",
				`if !yield("base", arg1_base) {`,
			},
			wantNotContains: []string{"stdlib", "[]app.Service"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assertCodegen(t, tt.cfg, tt.wantContains, tt.wantNotContains, tt.wantErrContains)
		})
	}
}

func TestTaggedConversionCodegen(t *testing.T) {
	const appPkg = "github.com/gendi-org/gendi/generator/testdata/app"

	for _, tt := range []struct {
		name            string
		constructor     string
		wantContains    []string
		wantNotContains []string
	}{
		{
			name:        "interface slice",
			constructor: appPkg + ".NewInterfaceConsumer",
			wantContains: []string{
				"arg0_seq_test_tag, err := c.getTaggedWithTestTag()",
				// The literal keeps an empty collection non-nil.
				"arg0_tagged_test_tag := []interface{}{}",
				"for _, item := range arg0_seq_test_tag {",
				"arg0_tagged_test_tag = append(arg0_tagged_test_tag, item)",
				"app.NewInterfaceConsumer(arg0_tagged_test_tag)",
			},
		},
		{
			// The element type of the parameter is a private alias of the
			// element type of the tag. The literal must not name the alias.
			name:            "private alias of the element type",
			constructor:     appPkg + ".NewAList",
			wantContains:    []string{"arg0_tagged_test_tag := []*app.A{}"},
			wantNotContains: []string{"localA"},
		},
		{
			// Hub is a non-nilable value type whose constructor returns an
			// error, so the conversion error path must return its zero value.
			name:            "value type error path",
			constructor:     appPkg + ".NewHub",
			wantContains:    []string{"return zero, fmt.Errorf"},
			wantNotContains: []string{"return nil, fmt.Errorf"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &di.Config{
				Tags: map[string]di.Tag{
					"test.tag": {ElementType: "*" + appPkg + ".A"},
				},
				Services: map[string]di.Service{
					"a": {
						Constructor: di.Constructor{Func: appPkg + ".NewA"},
						Tags:        []di.ServiceTag{{Name: "test.tag"}},
					},
					"consumer": {
						Constructor: di.Constructor{
							Func: tt.constructor,
							Args: []di.Argument{{Kind: di.ArgTagged, Value: "test.tag"}},
						},
						Public: true,
					},
				},
			}

			assertCodegen(t, cfg, tt.wantContains, tt.wantNotContains, nil)
		})
	}
}

func TestParameterCodegen(t *testing.T) {
	const appPkg = "github.com/gendi-org/gendi/generator/testdata/app"

	for _, tt := range []struct {
		name            string
		parameter       string
		defaultValue    di.Literal
		constructor     string
		wantContains    []string
		wantErrContains []string
	}{
		{
			name:         "string resolution and container options",
			parameter:    "log_prefix",
			defaultValue: di.NewStringLiteral("[app] "),
			constructor:  appPkg + ".NewLogger",
			wantContains: []string{
				"NewContainer",
				`.String("log_prefix")`,
				"WithContainerParameterCaster",
			},
		},
		{
			name:         "duration resolution",
			parameter:    "timeout",
			defaultValue: di.NewStringLiteral("1s"),
			constructor:  appPkg + ".NewTimer",
			wantContains: []string{`.Duration("timeout")`},
		},
		{
			// Value exceeds MaxInt32: as an untyped constant in the defaults
			// map it would fail to compile on 32-bit targets.
			name:         "integer default rendered as int64",
			parameter:    "timeout",
			defaultValue: di.NewIntLiteral(2147483648),
			constructor:  appPkg + ".NewTimer",
			wantContains: []string{"int64(2147483648)"},
		},
		{
			name:            "invalid default rejected",
			parameter:       "timeout",
			defaultValue:    di.NewStringLiteral("not-a-duration"),
			constructor:     appPkg + ".NewTimer",
			wantErrContains: []string{"cannot cast"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &di.Config{
				Parameters: map[string]di.Parameter{
					tt.parameter: {Value: tt.defaultValue},
				},
				Services: map[string]di.Service{
					"service": {
						Constructor: di.Constructor{
							Func: tt.constructor,
							Args: []di.Argument{{Kind: di.ArgParam, Value: tt.parameter}},
						},
						Public: true,
					},
				},
			}

			assertCodegen(t, cfg, tt.wantContains, nil, tt.wantErrContains)
		})
	}
}

func TestLiteralArguments(t *testing.T) {
	const appPkg = "github.com/gendi-org/gendi/generator/testdata/app"
	literalServerArgs := func(value di.Literal) []di.Argument {
		return []di.Argument{
			{Kind: di.ArgLiteral, Literal: di.NewStringLiteral("localhost")},
			{Kind: di.ArgLiteral, Literal: value},
		}
	}

	for _, tt := range []struct {
		name            string
		constructor     string
		args            []di.Argument
		wantContains    []string
		wantErrContains []string
	}{
		{
			name:        "null for nilable argument",
			constructor: appPkg + ".NewB",
			args: []di.Argument{
				{Kind: di.ArgLiteral, Literal: di.NewNullLiteral()},
			},
			wantContains: []string{"NewB(nil)"},
		},
		{
			name:            "string rejected",
			constructor:     appPkg + ".NewServerWithAddr",
			args:            literalServerArgs(di.NewStringLiteral("hello world")),
			wantErrContains: []string{"cannot use", "arg[1]"},
		},
		{
			name:            "null rejected",
			constructor:     appPkg + ".NewServerWithAddr",
			args:            literalServerArgs(di.NewNullLiteral()),
			wantErrContains: []string{"not nilable"},
		},
		{
			name:            "bool rejected",
			constructor:     appPkg + ".NewServerWithAddr",
			args:            literalServerArgs(di.NewBoolLiteral(true)),
			wantErrContains: []string{"cannot use"},
		},
		{
			// Go permits untyped float constants with integral values for
			// integer targets, so 5.0 must keep generating.
			name:         "integral float accepted",
			constructor:  appPkg + ".NewServerWithAddr",
			args:         literalServerArgs(di.NewFloatLiteral(5.0)),
			wantContains: []string{`NewServerWithAddr("localhost", 5.0)`},
		},
		{
			name:         "integral float above MaxInt64",
			constructor:  "math.Float64frombits",
			args:         []di.Argument{{Kind: di.ArgLiteral, Literal: di.NewFloatLiteral(1 << 63)}},
			wantContains: []string{"math.Float64frombits(9223372036854775808.0)"},
		},
		{
			name:         "float rounds to MaxFloat32",
			constructor:  "math.Float32bits",
			args:         []di.Argument{{Kind: di.ArgLiteral, Literal: di.NewFloatLiteral(3.4028235e38)}},
			wantContains: []string{"math.Float32bits(3.4028235e+38)"},
		},
		{
			name:        "integer for duration argument",
			constructor: appPkg + ".NewTimer",
			args: []di.Argument{
				{Kind: di.ArgLiteral, Literal: di.NewIntLiteral(5000000000)},
			},
			wantContains: []string{"NewTimer(5000000000)"},
		},
		{
			// Literals in variadic positions resolve against the element type
			// instead of the raw slice parameter.
			name:        "variadic duration strings",
			constructor: appPkg + ".NewTimed",
			args: []di.Argument{
				{Kind: di.ArgLiteral, Literal: di.NewStringLiteral("5s")},
				{Kind: di.ArgLiteral, Literal: di.NewStringLiteral("10s")},
			},
			wantContains: []string{"app.NewTimed("},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &di.Config{
				Services: map[string]di.Service{
					"service": {
						Constructor: di.Constructor{Func: tt.constructor, Args: tt.args},
						Public:      true,
					},
				},
			}

			assertCodegen(t, cfg, tt.wantContains, nil, tt.wantErrContains)
		})
	}
}

func TestServiceAliasCodegen(t *testing.T) {
	for _, tt := range []struct {
		name            string
		alias           di.Service
		wantContains    []string
		wantNotContains []string
		wantErrContains []string
	}{
		{
			name:            "public getter forwards to target",
			alias:           di.Service{Alias: "logger", Public: true},
			wantContains:    []string{"GetLoggerAlias", "return c.getLogger()"},
			wantNotContains: []string{"buildLoggerAlias"},
		},
		{
			name:            "shared rejected",
			alias:           di.Service{Alias: "logger", Shared: true},
			wantErrContains: []string{`service "logger.alias": alias cannot define shared`},
		},
		{
			name:            "tags rejected",
			alias:           di.Service{Alias: "logger", Tags: []di.ServiceTag{{Name: "loggers"}}},
			wantErrContains: []string{`service "logger.alias": alias cannot define tags; tag the target service instead`},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &di.Config{
				Parameters: map[string]di.Parameter{
					"log_prefix": {Value: di.NewStringLiteral("[app] ")},
				},
				Services: map[string]di.Service{
					"logger": {
						Constructor: di.Constructor{
							Func: "github.com/gendi-org/gendi/generator/testdata/app.NewLogger",
							Args: []di.Argument{{Kind: di.ArgParam, Value: "log_prefix"}},
						},
						Public: true,
					},
					"logger.alias": tt.alias,
				},
			}

			assertCodegen(t, cfg, tt.wantContains, tt.wantNotContains, tt.wantErrContains)
		})
	}
}

// A config built in Go has no "tags" key for the loader to check. The
// decorator pass must keep the tags of a decorated alias, so that the IR
// rejects them.
func TestDecoratedAliasWithTagsCodegen(t *testing.T) {
	const appPkg = "github.com/gendi-org/gendi/generator/testdata/app"

	cfg := &di.Config{
		Services: map[string]di.Service{
			"svc": {
				Constructor: di.Constructor{Func: appPkg + ".NewServiceBase"},
			},
			"svc.alias": {
				Alias:  "svc",
				Public: true,
				Tags:   []di.ServiceTag{{Name: "services"}},
			},
			"svc.alias.decorator": {
				Constructor: di.Constructor{
					Func: appPkg + ".NewServiceDecoratorA",
					Args: []di.Argument{{Kind: di.ArgInner}},
				},
				Decorates: "svc.alias",
			},
		},
	}

	assertCodegen(t, cfg, nil, nil, []string{`service "svc.alias": alias cannot define tags; tag the target service instead`})
}

func TestDecoratorPrivateGetterGeneration(t *testing.T) {
	const appPkg = "github.com/gendi-org/gendi/generator/testdata/app"

	for _, tt := range []struct {
		name             string
		cfg              *di.Config
		wantContains     []string
		wantNotContains  []string
		wantCountAtLeast map[string]int
	}{
		{
			name: "decorator chain",
			cfg: &di.Config{
				Services: map[string]di.Service{
					"svc": {
						Constructor: di.Constructor{Func: appPkg + ".NewServiceBase"},
						Public:      true,
						Shared:      true,
					},
					"svc.decoratorA": {
						Constructor: di.Constructor{
							Func: appPkg + ".NewServiceDecoratorA",
							Args: []di.Argument{{Kind: di.ArgInner}},
						},
						Decorates:          "svc",
						DecorationPriority: 10,
						Shared:             true,
					},
					"svc.decoratorB": {
						Constructor: di.Constructor{
							Func: appPkg + ".NewServiceDecoratorB",
							Args: []di.Argument{{Kind: di.ArgInner}},
						},
						Decorates:          "svc",
						DecorationPriority: 20,
						Shared:             true,
					},
				},
			},
			wantContains: []string{
				"getSvcDecoratorB",
				"getSvcDecoratorA",
				"getSvcDecoratorAInner",
				"svc_svc_decoratorB",
			},
			wantNotContains: []string{"svc_svc_decoratorA "},
		},
		{
			name: "referenced decorator",
			cfg: &di.Config{
				Services: map[string]di.Service{
					"svc": {
						Constructor: di.Constructor{Func: appPkg + ".NewServiceBase"},
					},
					"svc.decoratorA": {
						Constructor: di.Constructor{
							Func: appPkg + ".NewServiceDecoratorA",
							Args: []di.Argument{{Kind: di.ArgInner}},
						},
						Decorates:          "svc",
						DecorationPriority: 10,
					},
					"consumer": {
						Constructor: di.Constructor{
							Func: appPkg + ".NewConsumer",
							Args: []di.Argument{{Kind: di.ArgServiceRef, Value: "svc.decoratorA"}},
						},
						Public: true,
					},
				},
			},
			wantContains:    []string{"getSvcDecoratorA"},
			wantNotContains: []string{"svc_svc_decoratorA "},
		},
		{
			name: "public tag",
			cfg: &di.Config{
				Tags: map[string]di.Tag{
					"public.tag": {
						ElementType: appPkg + ".Service",
						Public:      true,
					},
				},
				Services: map[string]di.Service{
					"svc": {
						Constructor: di.Constructor{Func: appPkg + ".NewServiceBase"},
					},
					"svc.decorator": {
						Constructor: di.Constructor{
							Func: appPkg + ".NewServiceDecoratorA",
							Args: []di.Argument{{Kind: di.ArgInner}},
						},
						Decorates:          "svc",
						DecorationPriority: 10,
						Tags:               []di.ServiceTag{{Name: "public.tag"}},
					},
				},
			},
			wantContains:     []string{"func (c *Container) getSvcDecorator()"},
			wantCountAtLeast: map[string]int{"getSvcDecorator()": 2},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out := generate(t, tt.cfg)
			for _, want := range tt.wantContains {
				if !strings.Contains(out, want) {
					t.Errorf("expected generated code containing %q, got:\n%s", want, out)
				}
			}
			for _, unwanted := range tt.wantNotContains {
				if strings.Contains(out, unwanted) {
					t.Errorf("expected generated code not to contain %q, got:\n%s", unwanted, out)
				}
			}
			for value, minCount := range tt.wantCountAtLeast {
				if got := strings.Count(out, value); got < minCount {
					t.Errorf("generated code contains %q %d times, want at least %d:\n%s", value, got, minCount, out)
				}
			}
		})
	}
}

func TestDeclaredServiceTypeAssignability(t *testing.T) {
	for _, tt := range []struct {
		name     string
		services map[string]di.Service
	}{
		{
			name: "constructor result",
			services: map[string]di.Service{
				"svc": {
					Type: "github.com/gendi-org/gendi/generator/testdata/app.Service",
					Constructor: di.Constructor{
						Func: "github.com/gendi-org/gendi/generator/testdata/app.NewServiceBaseConcrete",
					},
					Public: true,
				},
			},
		},
		{
			name: "decorator result",
			services: map[string]di.Service{
				"svc": {
					Type: "github.com/gendi-org/gendi/generator/testdata/app.Service",
					Constructor: di.Constructor{
						Func: "github.com/gendi-org/gendi/generator/testdata/app.NewServiceBaseConcrete",
					},
					Public: true,
				},
				"svc.decorator": {
					Constructor: di.Constructor{
						Func: "github.com/gendi-org/gendi/generator/testdata/app.NewServiceDecoratorAConcrete",
						Args: []di.Argument{
							{Kind: di.ArgInner},
						},
					},
					Decorates:          "svc",
					DecorationPriority: 10,
				},
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := generateErr(t, &di.Config{Services: tt.services}); err != nil {
				t.Fatalf("generate failed: %v", err)
			}
		})
	}
}

func TestGenericCodegen(t *testing.T) {
	const genericPkg = "github.com/gendi-org/gendi/generator/testdata/generics"

	tests := []struct {
		name         string
		serviceType  string
		constructor  di.Constructor
		wantContains []string
	}{
		{
			name: "named type argument",
			constructor: di.Constructor{
				Func: genericPkg + ".NewChan[" + genericPkg + ".Event]",
				Args: []di.Argument{{Kind: di.ArgLiteral, Literal: di.NewIntLiteral(100)}},
			},
			wantContains: []string{"NewChan[generics.Event]", "chan generics.Event"},
		},
		{
			name: "generic result type",
			constructor: di.Constructor{
				Func: genericPkg + ".NewPool[" + genericPkg + ".Message]",
				Args: []di.Argument{{Kind: di.ArgLiteral, Literal: di.NewIntLiteral(10)}},
			},
			wantContains: []string{"NewPool[generics.Message]", "*generics.Pool[generics.Message]"},
		},
		{
			name:        "explicit generic service type",
			serviceType: "*" + genericPkg + ".Pool[" + genericPkg + ".Message]",
			constructor: di.Constructor{
				Func: genericPkg + ".NewPool[" + genericPkg + ".Message]",
				Args: []di.Argument{{Kind: di.ArgLiteral, Literal: di.NewIntLiteral(10)}},
			},
			wantContains: []string{"*generics.Pool[generics.Message]"},
		},
		{
			name: "slice type argument",
			constructor: di.Constructor{
				Func: genericPkg + ".NewSlice[[]" + genericPkg + ".Event]",
				Args: []di.Argument{{Kind: di.ArgLiteral, Literal: di.NewIntLiteral(10)}},
			},
			wantContains: []string{"NewSlice[[]generics.Event]"},
		},
		{
			name: "multiple type arguments",
			constructor: di.Constructor{
				Func: genericPkg + ".NewMap[string, " + genericPkg + ".Event]",
			},
			wantContains: []string{"NewMap[string, generics.Event]", "map[string]generics.Event"},
		},
		{
			name: "channel type argument",
			constructor: di.Constructor{
				Func: genericPkg + ".NewChan[chan " + genericPkg + ".Event]",
				Args: []di.Argument{{Kind: di.ArgLiteral, Literal: di.NewIntLiteral(5)}},
			},
			wantContains: []string{"NewChan[chan generics.Event]", "chan chan generics.Event"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &di.Config{
				Services: map[string]di.Service{
					"service": {
						Type:        tt.serviceType,
						Constructor: tt.constructor,
						Public:      true,
					},
				},
			}

			assertCodegen(t, cfg, tt.wantContains, nil, nil)
		})
	}
}

func TestGenericValidationErrors(t *testing.T) {
	const genericPkg = "github.com/gendi-org/gendi/generator/testdata/generics"

	tests := []struct {
		name            string
		service         di.Service
		wantErrContains []string
	}{
		{
			name: "generic function without type arguments",
			service: di.Service{
				Constructor: di.Constructor{
					Func: genericPkg + ".NewChan",
					Args: []di.Argument{{Kind: di.ArgLiteral, Literal: di.NewIntLiteral(100)}},
				},
			},
			wantErrContains: []string{"generic function", "requires"},
		},
		{
			name: "generic type without type arguments",
			service: di.Service{
				Type: genericPkg + ".Pool",
				Constructor: di.Constructor{
					Func: genericPkg + ".NewPool[" + genericPkg + ".Message]",
					Args: []di.Argument{{Kind: di.ArgLiteral, Literal: di.NewIntLiteral(10)}},
				},
			},
			wantErrContains: []string{"generic type", "requires"},
		},
		{
			name: "non-generic type with type arguments",
			service: di.Service{
				Type: genericPkg + ".Event[string]",
				Constructor: di.Constructor{
					Func: genericPkg + ".NewChan[" + genericPkg + ".Event]",
					Args: []di.Argument{{Kind: di.ArgLiteral, Literal: di.NewIntLiteral(10)}},
				},
			},
			wantErrContains: []string{"not generic"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := tt.service
			service.Public = true
			cfg := &di.Config{Services: map[string]di.Service{"service": service}}

			assertCodegen(t, cfg, nil, nil, tt.wantErrContains)
		})
	}
}

func TestSpreadArguments(t *testing.T) {
	tests := []struct {
		name            string
		cfg             *di.Config
		wantContains    []string
		wantErrContains []string
	}{
		{
			name: "service reference",
			cfg: &di.Config{
				Services: map[string]di.Service{
					"handler.a": {
						Constructor: di.Constructor{
							Func: "github.com/gendi-org/gendi/generator/testdata/app.NewHandlerA",
						},
					},
					"handler.b": {
						Constructor: di.Constructor{
							Func: "github.com/gendi-org/gendi/generator/testdata/app.NewHandlerB",
						},
					},
					"all_handlers": {
						Constructor: di.Constructor{
							Func: "github.com/gendi-org/gendi/generator/testdata/app.GetAllHandlers",
							Args: []di.Argument{
								{Kind: di.ArgServiceRef, Value: "handler.a"},
								{Kind: di.ArgServiceRef, Value: "handler.a"},
							},
						},
						Shared: true,
					},
					"server": {
						Constructor: di.Constructor{
							Func: "github.com/gendi-org/gendi/generator/testdata/app.NewServer",
							Args: []di.Argument{
								{Kind: di.ArgServiceRef, Value: "all_handlers", Spread: true},
							},
						},
						Public: true,
					},
				},
			},
			wantContains: []string{"NewServer(", "...", "getAllHandlers()"},
		},
		{
			name: "tagged services",
			cfg: &di.Config{
				Tags: map[string]di.Tag{
					"handler": {
						ElementType: "github.com/gendi-org/gendi/generator/testdata/app.Handler",
					},
				},
				Services: map[string]di.Service{
					"handler.a": {
						Constructor: di.Constructor{
							Func: "github.com/gendi-org/gendi/generator/testdata/app.NewHandlerA",
						},
						Tags: []di.ServiceTag{{Name: "handler"}},
					},
					"handler.b": {
						Constructor: di.Constructor{
							Func: "github.com/gendi-org/gendi/generator/testdata/app.NewHandlerB",
						},
						Tags: []di.ServiceTag{{Name: "handler"}},
					},
					"server": {
						Constructor: di.Constructor{
							Func: "github.com/gendi-org/gendi/generator/testdata/app.NewServer",
							Args: []di.Argument{
								{Kind: di.ArgTagged, Value: "handler", Spread: true},
							},
						},
						Public: true,
					},
				},
			},
			wantContains: []string{"NewServer(", "...", "handler"},
		},
		{
			name: "two spreads",
			cfg: &di.Config{Services: map[string]di.Service{
				"result": {
					Public: true,
					Constructor: di.Constructor{
						Func: "path.Join",
						Args: []di.Argument{
							{Kind: di.ArgTagged, Value: "first", Spread: true},
							{Kind: di.ArgTagged, Value: "second", Spread: true},
						},
					},
				},
			}},
			wantErrContains: []string{"only one spread allowed"},
		},
		{
			name: "after regular argument",
			cfg: &di.Config{
				Services: map[string]di.Service{
					"handler.a": {
						Constructor: di.Constructor{
							Func: "github.com/gendi-org/gendi/generator/testdata/app.NewHandlerA",
						},
					},
					"handler.b": {
						Constructor: di.Constructor{
							Func: "github.com/gendi-org/gendi/generator/testdata/app.NewHandlerB",
						},
					},
					"more_handlers": {
						Constructor: di.Constructor{
							Func: "github.com/gendi-org/gendi/generator/testdata/app.GetAllHandlers",
							Args: []di.Argument{
								{Kind: di.ArgServiceRef, Value: "handler.a"},
								{Kind: di.ArgServiceRef, Value: "handler.a"},
							},
						},
						Shared: true,
					},
					"server": {
						Constructor: di.Constructor{
							Func: "github.com/gendi-org/gendi/generator/testdata/app.NewPrefixedServer",
							Args: []di.Argument{
								{Kind: di.ArgLiteral, Literal: di.NewStringLiteral("api")},
								{Kind: di.ArgServiceRef, Value: "more_handlers", Spread: true},
							},
						},
						Public: true,
					},
				},
			},
			wantContains: []string{"NewPrefixedServer(", "...", "getHandlerA()", "getMoreHandlers()"},
		},
		{
			name: "mixed with positional variadic argument",
			cfg: &di.Config{
				Services: map[string]di.Service{
					"handler.a": {
						Constructor: di.Constructor{
							Func: "github.com/gendi-org/gendi/generator/testdata/app.NewHandlerA",
						},
					},
					"more_handlers": {
						Constructor: di.Constructor{
							Func: "github.com/gendi-org/gendi/generator/testdata/app.GetAllHandlers",
							Args: []di.Argument{
								{Kind: di.ArgServiceRef, Value: "handler.a"},
								{Kind: di.ArgServiceRef, Value: "handler.a"},
							},
						},
					},
					"server": {
						Constructor: di.Constructor{
							Func: "github.com/gendi-org/gendi/generator/testdata/app.NewServer",
							Args: []di.Argument{
								{Kind: di.ArgServiceRef, Value: "handler.a"},
								{Kind: di.ArgServiceRef, Value: "more_handlers", Spread: true},
							},
						},
						Public: true,
					},
				},
			},
			wantErrContains: []string{"positional variadic"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertCodegen(t, tt.cfg, tt.wantContains, nil, tt.wantErrContains)
		})
	}
}

func TestSpreadVariablesAndFields(t *testing.T) {
	for _, tt := range []struct {
		arg  string
		want string
	}{
		{"!spread:!go:os.Args", "path.Join(os.Args...)"},
		{"!spread:!field:@command.Args", "path.Join(arg0_command.Args...)"},
		{"!spread:!field:!go:go/build.Default.ReleaseTags", "path.Join(build.Default.ReleaseTags...)"},
	} {
		t.Run(tt.arg, func(t *testing.T) {
			arg, err := yaml.ParseArgumentString(tt.arg)
			if err != nil {
				t.Fatal(err)
			}
			cfg := di.NewConfig()
			if arg.Kind == di.ArgFieldAccessService {
				cfg.Services["command"] = di.Service{Constructor: di.Constructor{
					Func: "os/exec.Command",
					Args: []di.Argument{{Kind: di.ArgLiteral, Literal: di.NewStringLiteral("./tool")}},
				}}
			}
			cfg.Services["result"] = di.Service{
				Public:      true,
				Constructor: di.Constructor{Func: "path.Join", Args: []di.Argument{arg}},
			}
			assertCodegen(t, cfg, []string{tt.want}, nil, nil)
		})
	}
}

func TestSpecialArgumentDependencyErrorsPropagated(t *testing.T) {
	const appPkg = "github.com/gendi-org/gendi/generator/testdata/app"

	for _, tt := range []struct {
		name   string
		cfg    *di.Config
		getter string
	}{
		{
			name: "spread service reference",
			cfg: &di.Config{
				Services: map[string]di.Service{
					"handler.a": {
						Constructor: di.Constructor{Func: appPkg + ".NewHandlerA"},
					},
					"all_handlers": {
						Constructor: di.Constructor{
							Func: appPkg + ".GetAllHandlersWithError",
							Args: []di.Argument{
								{Kind: di.ArgServiceRef, Value: "handler.a"},
								{Kind: di.ArgServiceRef, Value: "handler.a"},
							},
						},
					},
					"server": {
						Constructor: di.Constructor{
							Func: appPkg + ".NewServer",
							Args: []di.Argument{{Kind: di.ArgServiceRef, Value: "all_handlers", Spread: true}},
						},
						Public: true,
					},
				},
			},
			getter: "getAllHandlers",
		},
		{
			name: "service field access",
			cfg: &di.Config{
				Services: map[string]di.Service{
					"config": {
						Constructor: di.Constructor{Func: appPkg + ".LoadConfigWithError"},
					},
					"server": {
						Constructor: di.Constructor{
							Func: appPkg + ".NewLogger",
							Args: []di.Argument{{Kind: di.ArgFieldAccessService, Value: "config.Host"}},
						},
						Public: true,
					},
				},
			},
			getter: "getConfig",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			getterCall := "c." + tt.getter + "()"
			assertCodegen(
				t,
				tt.cfg,
				[]string{", err := " + getterCall},
				[]string{", _ := " + getterCall},
				nil,
			)
		})
	}
}

func TestParameterDefaultTargetSize(t *testing.T) {
	t.Setenv("GOOS", "linux")
	t.Setenv("CGO_ENABLED", "0")
	for _, tt := range []struct {
		constructor string
		value       di.Literal
		method      string
		wantErr     string
	}{
		{"strconv.Itoa", di.NewIntLiteral(1 << 31), "Int", "overflows int32"},
		{"math/bits.Len", di.NewStringLiteral("4294967296"), "Uint", "overflows uint32"},
	} {
		t.Run(tt.constructor, func(t *testing.T) {
			cfg := di.NewConfig()
			cfg.Parameters["number"] = di.Parameter{
				Value:     tt.value,
				SourceLoc: srcloc.NewLocation("gendi.yaml", 2, 3),
			}
			cfg.Services["service"] = di.Service{
				Constructor: di.Constructor{
					Func: tt.constructor,
					Args: []di.Argument{{Kind: di.ArgParam, Value: "number"}},
				},
				Public: true,
			}
			t.Setenv("GOARCH", "386")
			assertCodegen(t, cfg, nil, nil, []string{"gendi.yaml:2:3", `parameter "number" default`, tt.wantErr})
			t.Setenv("GOARCH", "amd64")
			assertCodegen(t, cfg, []string{"paramsResolver." + tt.method + `("number")`}, nil, nil)
		})
	}
}

func TestTargetIntegerSize(t *testing.T) {
	t.Setenv("GOOS", "linux")
	t.Setenv("CGO_ENABLED", "0")
	large := di.Argument{Kind: di.ArgGoRef, Value: "math.MaxInt64"}
	for _, tt := range []struct {
		constructor string
		args        []di.Argument
		target      string
	}{
		{"strconv.Itoa", []di.Argument{large}, "int"},
		{"fmt.Sprint", []di.Argument{large}, "int"},
		{"math/bits.Len", []di.Argument{large}, "uint"},
		{"math.Pow10", []di.Argument{{Kind: di.ArgLiteral, Literal: di.NewIntLiteral(1 << 32)}}, "int"},
		{"os.NewFile", []di.Argument{large, {Kind: di.ArgLiteral, Literal: di.NewStringLiteral("name")}}, "uintptr"},
	} {
		t.Run(tt.constructor, func(t *testing.T) {
			cfg := di.NewConfig()
			cfg.Services["service"] = di.Service{
				Constructor: di.Constructor{Func: tt.constructor, Args: tt.args},
				Public:      true,
			}
			t.Setenv("GOARCH", "386")
			assertCodegen(t, cfg, nil, nil, []string{"arg[0]", "overflows " + tt.target})
			t.Setenv("GOARCH", "amd64")
			generate(t, cfg)
		})
	}
}

func TestGoRefArguments(t *testing.T) {
	const appPkg = "github.com/gendi-org/gendi/generator/testdata/app"

	tests := []struct {
		name            string
		constructor     string
		value           string
		wantContains    []string
		wantErrContains []string
	}{
		{
			name:         "maximum byte",
			constructor:  "unicode/utf8.RuneStart",
			value:        "math.MaxUint8",
			wantContains: []string{"utf8.RuneStart(math.MaxUint8)"},
		},
		{
			name:            "byte overflow",
			constructor:     "unicode/utf8.RuneStart",
			value:           "math.MaxUint16",
			wantErrContains: []string{"gendi.yaml:6:14", `service "service" arg[0]`, "math.MaxUint16", "overflows byte"},
		},
		{
			name:         "typed constant with a matching type",
			constructor:  appPkg + ".NewTimer",
			value:        "time.Second",
			wantContains: []string{"NewTimer(time.Second)"},
		},
		{
			name:            "typed constant with a value that fits",
			constructor:     "unicode/utf8.RuneStart",
			value:           "time.Nanosecond",
			wantErrContains: []string{"time.Nanosecond", "not assignable to byte"},
		},
		{
			name:         "standard library variable",
			constructor:  appPkg + ".NewWriter",
			value:        "os.Stdout",
			wantContains: []string{"os.Stdout", "NewWriter(os.Stdout)"},
		},
		{
			name:         "package-level variable",
			constructor:  appPkg + ".NewLogger",
			value:        appPkg + ".DefaultPrefix",
			wantContains: []string{"app.DefaultPrefix", "NewLogger(app.DefaultPrefix)"},
		},
		{
			name:            "type mismatch",
			constructor:     appPkg + ".NewLogger",
			value:           "os.Stdout",
			wantErrContains: []string{"not assignable"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &di.Config{
				Services: map[string]di.Service{
					"service": {
						Constructor: di.Constructor{
							Func: tt.constructor,
							Args: []di.Argument{{
								Kind:      di.ArgGoRef,
								Value:     tt.value,
								SourceLoc: srcloc.NewLocation("gendi.yaml", 6, 14),
							}},
						},
						Public: true,
					},
				},
			}

			assertCodegen(t, cfg, tt.wantContains, nil, tt.wantErrContains)
		})
	}
}

func TestFieldAccessArguments(t *testing.T) {
	const appPkg = "github.com/gendi-org/gendi/generator/testdata/app"

	tests := []struct {
		name            string
		constructor     string
		args            []di.Argument
		withConfig      bool
		wantContains    []string
		wantErrContains []string
	}{
		{
			name:        "service fields",
			constructor: appPkg + ".NewServerWithAddr",
			args: []di.Argument{
				{Kind: di.ArgFieldAccessService, Value: "config.Host"},
				{Kind: di.ArgFieldAccessService, Value: "config.Port"},
			},
			withConfig:   true,
			wantContains: []string{".Host", ".Port"},
		},
		{
			name:         "nested service field",
			constructor:  appPkg + ".NewLogger",
			args:         []di.Argument{{Kind: di.ArgFieldAccessService, Value: "config.Database.DSN"}},
			withConfig:   true,
			wantContains: []string{".Database.DSN"},
		},
		{
			name:         "Go reference field",
			constructor:  appPkg + ".NewTimer",
			args:         []di.Argument{{Kind: di.ArgFieldAccessGo, Value: "net/http.DefaultClient.Timeout"}},
			wantContains: []string{"http.DefaultClient.Timeout"},
		},
		{
			name:            "type mismatch",
			constructor:     appPkg + ".NewTimer",
			args:            []di.Argument{{Kind: di.ArgFieldAccessService, Value: "config.Host"}},
			withConfig:      true,
			wantErrContains: []string{"not assignable"},
		},
		{
			name:            "unknown field",
			constructor:     appPkg + ".NewLogger",
			args:            []di.Argument{{Kind: di.ArgFieldAccessService, Value: "config.NonExistentField"}},
			withConfig:      true,
			wantErrContains: []string{"not found"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			services := map[string]di.Service{
				"consumer": {
					Constructor: di.Constructor{Func: tt.constructor, Args: tt.args},
					Public:      true,
				},
			}
			if tt.withConfig {
				services["config"] = di.Service{
					Constructor: di.Constructor{Func: appPkg + ".LoadConfig"},
				}
			}
			cfg := &di.Config{Services: services}

			assertCodegen(t, cfg, tt.wantContains, nil, tt.wantErrContains)
		})
	}
}

func TestDecoratorOnAlias(t *testing.T) {
	cfg := &di.Config{
		Services: map[string]di.Service{
			"svc": {
				Constructor: di.Constructor{
					Func: "github.com/gendi-org/gendi/generator/testdata/app.NewServiceBase",
				},
				Public: true,
			},
			"svc.alias": {
				Alias:  "svc",
				Public: true,
			},
			"svc.decorator": {
				Constructor: di.Constructor{
					Func: "github.com/gendi-org/gendi/generator/testdata/app.NewServiceDecoratorA",
					Args: []di.Argument{
						{Kind: di.ArgInner},
					},
				},
				Decorates:          "svc.alias",
				DecorationPriority: 10,
			},
		},
	}

	out := generate(t, cfg)

	// Verify that both base and decorator constructors are used in generated code
	if !strings.Contains(out, "NewServiceBase(") {
		t.Fatalf("expected generated code to build underlying service for decorated alias")
	}
	if !strings.Contains(out, "NewServiceDecoratorA(") {
		t.Fatalf("expected generated code to build decorator")
	}
}

func TestDecoratorSpreadInnerRejected(t *testing.T) {
	cfg := &di.Config{
		Services: map[string]di.Service{
			"svc": {
				Constructor: di.Constructor{
					Func: "github.com/gendi-org/gendi/generator/testdata/app.NewServiceBase",
				},
				Public: true,
			},
			"svc.decorator": {
				Constructor: di.Constructor{
					Func: "github.com/gendi-org/gendi/generator/testdata/app.NewServiceDecoratorA",
					Args: []di.Argument{
						{Kind: di.ArgInner, Value: "@.inner", Spread: true},
					},
				},
				Decorates: "svc",
			},
		},
	}

	err := generateErr(t, cfg)
	if err == nil {
		t.Fatal("expected unsupported !spread:@.inner error")
	}
	if !strings.Contains(err.Error(), "!spread:@.inner is not supported") {
		t.Fatalf("expected unsupported spread-inner error, got: %v", err)
	}
}

func TestDecoratorStorage(t *testing.T) {
	const appPkg = "github.com/gendi-org/gendi/generator/testdata/app"

	for _, tt := range []struct {
		name            string
		baseShared      bool
		decoratorShared bool
		decoratorPublic bool
		wantContains    []string
		wantNotContains []string
		wantExactCounts map[string]int
	}{
		{
			name:            "shared base and shared decorator",
			baseShared:      true,
			decoratorShared: true,
			decoratorPublic: true,
			wantContains: []string{
				"svc_svc_decorator ",
				"if c.svc_svc_decorator != nil",
				"return c.getSvcDecorator()",
			},
			wantNotContains: []string{"svc_svc "},
			wantExactCounts: map[string]int{"if c.svc_svc_decorator != nil": 1},
		},
		{
			name:            "shared base and non-shared decorator",
			baseShared:      true,
			wantContains:    []string{"svc_svc_decorator_inner "},
			wantNotContains: []string{"svc_svc_decorator "},
		},
		{
			name:            "non-shared base and shared decorator",
			decoratorShared: true,
			wantContains:    []string{"svc_svc_decorator "},
			wantNotContains: []string{"svc_svc_decorator_inner "},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &di.Config{
				Services: map[string]di.Service{
					"svc": {
						Constructor: di.Constructor{Func: appPkg + ".NewServiceBase"},
						Public:      true,
						Shared:      tt.baseShared,
					},
					"svc.decorator": {
						Constructor: di.Constructor{
							Func: appPkg + ".NewServiceDecoratorA",
							Args: []di.Argument{{Kind: di.ArgInner}},
						},
						Decorates: "svc",
						Public:    tt.decoratorPublic,
						Shared:    tt.decoratorShared,
					},
				},
			}

			out := generate(t, cfg)
			for _, want := range tt.wantContains {
				if !strings.Contains(out, want) {
					t.Errorf("expected generated code containing %q, got:\n%s", want, out)
				}
			}
			for _, unwanted := range tt.wantNotContains {
				if strings.Contains(out, unwanted) {
					t.Errorf("expected generated code not to contain %q, got:\n%s", unwanted, out)
				}
			}
			for value, wantCount := range tt.wantExactCounts {
				if got := strings.Count(out, value); got != wantCount {
					t.Errorf("generated code contains %q %d times, want %d:\n%s", value, got, wantCount, out)
				}
			}
		})
	}
}

func TestMustGettersGenerated(t *testing.T) {
	cfg := &di.Config{
		Services: map[string]di.Service{
			"foo": {
				Constructor: di.Constructor{
					Func: "github.com/gendi-org/gendi/generator/testdata/app.NewA",
				},
				Public: true,
			},
			"bar": {
				Constructor: di.Constructor{
					Func: "github.com/gendi-org/gendi/generator/testdata/app.NewC",
				},
				Public: true,
			},
			"internal": {
				Constructor: di.Constructor{
					Func: "github.com/gendi-org/gendi/generator/testdata/app.NewServiceBase",
				},
				Public: false, // not public
			},
		},
	}

	out := generate(t, cfg)

	// Check that onMustCallFailed field is present
	if !strings.Contains(out, "onMustCallFailed func(serviceName string, err error)") {
		t.Errorf("expected onMustCallFailed field in Container struct")
	}

	// Check that WithContainerErrorHandler is generated
	if !strings.Contains(out, "func WithContainerErrorHandler(handler func(serviceName string, err error)) ContainerOption") {
		t.Errorf("expected WithContainerErrorHandler function")
	}

	// Check that NewContainer accepts options
	if !strings.Contains(out, "func NewContainer(params parameters.Provider, opts ...ContainerOption)") {
		t.Errorf("expected NewContainer to accept options")
	}

	// Check that Must* methods are generated for public services
	if !strings.Contains(out, "func (c *Container) MustFoo()") {
		t.Errorf("expected MustFoo method")
	}
	if !strings.Contains(out, "func (c *Container) MustBar()") {
		t.Errorf("expected MustBar method")
	}

	// Check that Must* methods are NOT generated for private services
	if strings.Contains(out, "func (c *Container) MustInternal()") {
		t.Errorf("unexpected MustInternal method for private service")
	}

	// Check that Must* methods call onMustCallFailed callback
	if !strings.Contains(out, "c.onMustCallFailed(") {
		t.Errorf("expected Must methods to call onMustCallFailed callback")
	}

	// Check that Must* methods panic after callback
	if !strings.Contains(out, `panic(err)`) {
		t.Errorf("expected Must methods to panic after onMustCallFailed")
	}
}

func TestFmtImport(t *testing.T) {
	for _, tt := range []struct {
		name       string
		cfg        *di.Config
		wantImport bool
	}{
		{
			name: "omitted without error handling",
			cfg: &di.Config{
				Services: map[string]di.Service{
					"a": {
						Constructor: di.Constructor{
							Func: "github.com/gendi-org/gendi/generator/testdata/app.NewA",
						},
						Public: true,
					},
				},
			},
		},
		{
			name: "included with error handling",
			cfg: &di.Config{
				Services: map[string]di.Service{
					"a": {
						Constructor: di.Constructor{
							Func: "github.com/gendi-org/gendi/generator/testdata/app.NewA",
						},
					},
					"b": {
						Constructor: di.Constructor{
							Func: "github.com/gendi-org/gendi/generator/testdata/app.NewB",
							Args: []di.Argument{
								{Kind: di.ArgServiceRef, Value: "a"},
							},
						},
						Public: true,
					},
				},
			},
			wantImport: true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out := generate(t, tt.cfg)
			if got := strings.Contains(out, "\"fmt\""); got != tt.wantImport {
				t.Fatalf("fmt import present = %t, want %t:\n%s", got, tt.wantImport, out)
			}
			if !tt.wantImport && strings.Contains(out, "fmt.") {
				t.Fatalf("expected no fmt usage in generated code:\n%s", out)
			}
		})
	}
}

func TestServiceRefTypeMismatchFailsGeneration(t *testing.T) {
	cfg := &di.Config{
		Services: map[string]di.Service{
			"c": {
				Constructor: di.Constructor{
					Func: "github.com/gendi-org/gendi/generator/testdata/app.NewC",
				},
			},
			"b": {
				Constructor: di.Constructor{
					Func: "github.com/gendi-org/gendi/generator/testdata/app.NewB",
					Args: []di.Argument{
						{Kind: di.ArgServiceRef, Value: "c"},
					},
				},
				Public: true,
			},
		},
	}

	err := generateErr(t, cfg)
	if err == nil || !strings.Contains(err.Error(), "not assignable") {
		t.Fatalf("expected type mismatch error, got %v", err)
	}
}

func TestUserPackageNamedParameters(t *testing.T) {
	// The gendi parameters package is always imported unaliased, so a user
	// package with the same name must get a distinct alias even when the
	// config declares no parameters.
	cfg := &di.Config{
		Services: map[string]di.Service{
			"store": {
				Constructor: di.Constructor{
					Func: "github.com/gendi-org/gendi/generator/testdata/parameters.NewStore",
				},
				Public: true,
			},
		},
	}

	out := generate(t, cfg)
	if !strings.Contains(out, "parameters2 \"github.com/gendi-org/gendi/generator/testdata/parameters\"") {
		t.Fatalf("expected user parameters package to get a distinct alias:\n%s", out)
	}
}

func TestEmitTwiceOnSameConfig(t *testing.T) {
	// pipeline.Build must not mutate the caller's config: a second Emit on
	// the same config used to fail on the .inner services added by the first.
	cfg := &di.Config{
		Services: map[string]di.Service{
			"svc": {
				Constructor: di.Constructor{
					Func: "github.com/gendi-org/gendi/generator/testdata/app.NewServiceBase",
				},
				Public: true,
				Shared: true,
			},
			"svc.decorator": {
				Constructor: di.Constructor{
					Func: "github.com/gendi-org/gendi/generator/testdata/app.NewServiceDecoratorA",
					Args: []di.Argument{
						{Kind: di.ArgInner},
					},
				},
				Decorates: "svc",
				Shared:    true,
			},
		},
	}

	first := generate(t, cfg)
	second := generate(t, cfg)
	if first != second {
		t.Fatalf("expected identical output from repeated Emit")
	}
	if _, ok := cfg.Services["svc.decorator.inner"]; ok {
		t.Fatalf("expected caller's config to stay unmodified")
	}
}

func TestBuildTagsReachTypeResolver(t *testing.T) {
	cfg := &di.Config{
		Services: map[string]di.Service{
			"svc": {
				Constructor: di.Constructor{
					// NewService lives in a file guarded by //go:build taggedsvc,
					// so type resolution only succeeds when the build tags are
					// passed through to the package loader.
					Func: "github.com/gendi-org/gendi/generator/testdata/tagged.NewService",
				},
				Public: true,
			},
		},
	}

	code, err := pipeline.Emit(cfg, testEmitOptions(t, "taggedsvc"))
	if err != nil {
		t.Fatalf("emit failed: %v", err)
	}

	out := string(code)
	if !strings.Contains(out, "//go:build taggedsvc\n") {
		t.Fatalf("expected //go:build header in output:\n%s", out)
	}
	if strings.Contains(out, "// +build") {
		t.Fatalf("unexpected legacy // +build line in output:\n%s", out)
	}
}

// TestDecoratedTagKeyCodegen checks that a decorator does not change the key
// of the decorated service, as in Symfony: the outermost decorator is keyed by
// the ID that it replaces.
func TestDecoratedTagKeyCodegen(t *testing.T) {
	const appPkg = "github.com/gendi-org/gendi/generator/testdata/app"

	handlerTag := []di.ServiceTag{{Name: "handler"}}
	users := func(tags []di.ServiceTag) di.Service {
		return di.Service{
			Constructor:   di.Constructor{Func: appPkg + ".NewHandlerA"},
			Autoconfigure: true,
			Tags:          tags,
		}
	}
	decorator := func(base string, priority int, tags []di.ServiceTag) di.Service {
		return di.Service{
			Decorates:          base,
			DecorationPriority: priority,
			Constructor: di.Constructor{
				Func: appPkg + ".NewLoggingHandler",
				Args: []di.Argument{{Kind: di.ArgInner}},
			},
			Autoconfigure: true,
			Tags:          tags,
		}
	}
	registry := di.Service{
		Constructor: di.Constructor{
			Func: appPkg + ".NewHandlerRegistry",
			Args: []di.Argument{{Kind: di.ArgTagged, Value: "handler"}},
		},
		Public: true,
	}
	explicit := map[string]di.Tag{"handler": {ElementType: appPkg + ".Handler"}}
	autoconfigured := map[string]di.Tag{"handler": {ElementType: appPkg + ".Handler", Autoconfigure: true}}

	for _, tt := range []struct {
		name            string
		tags            map[string]di.Tag
		services        map[string]di.Service
		wantContains    []string
		wantNotContains []string
	}{
		{
			name:         "autoconfigure without a decorator",
			tags:         autoconfigured,
			services:     map[string]di.Service{"users": users(nil)},
			wantContains: []string{`if !yield("users", arg1_users) {`},
		},
		{
			name: "autoconfigure and a decorator",
			tags: autoconfigured,
			services: map[string]di.Service{
				"users":         users(nil),
				"users.logging": decorator("users", 0, nil),
			},
			wantContains:    []string{`if !yield("users", arg1_users_logging) {`},
			wantNotContains: []string{`yield("users.logging"`},
		},
		{
			name: "tag on the base and a decorator",
			tags: explicit,
			services: map[string]di.Service{
				"users":         users(handlerTag),
				"users.logging": decorator("users", 0, nil),
			},
			wantContains:    []string{`if !yield("users", arg1_users_logging) {`},
			wantNotContains: []string{`yield("users.logging"`, "arg2_"},
		},
		{
			name: "tag on the decorator",
			tags: explicit,
			services: map[string]di.Service{
				"users":         users(nil),
				"users.logging": decorator("users", 0, handlerTag),
			},
			wantContains:    []string{`if !yield("users", arg1_users_logging) {`},
			wantNotContains: []string{`yield("users.logging"`},
		},
		{
			// The entry of the decorator replaces the entry of the base, so
			// the collection has one element, not a duplicate key.
			name: "tags on both",
			tags: explicit,
			services: map[string]di.Service{
				"users":         users(handlerTag),
				"users.logging": decorator("users", 0, handlerTag),
			},
			wantContains:    []string{`if !yield("users", arg1_users_logging) {`},
			wantNotContains: []string{"arg2_"},
		},
		{
			// The config has no difference between the alias that the user
			// wrote and the alias that DecoratorPass made.
			name: "autoconfigure, a decorator and a user alias",
			tags: autoconfigured,
			services: map[string]di.Service{
				"users":         users(nil),
				"users.logging": decorator("users", 0, nil),
				"api.users":     {Alias: "users.logging", Public: true},
			},
			wantContains:    []string{`if !yield("users", arg1_users_logging) {`},
			wantNotContains: []string{`yield("users.logging"`, `yield("api.users"`},
		},
		{
			// The inner decorator keeps its own tag under its own ID. Only
			// the outermost decorator takes the key of the base.
			name: "chain with a tag of the same name on the inner decorator",
			tags: explicit,
			services: map[string]di.Service{
				"users":         users(handlerTag),
				"users.cache":   decorator("users", 10, handlerTag),
				"users.logging": decorator("users", 20, nil),
			},
			// Without sort_by, the collection is in the order of service IDs.
			wantContains: []string{
				`if !yield("users.cache", arg1_users_cache) {`,
				`if !yield("users", arg2_users_logging) {`,
			},
		},
		{
			// The decorator replaces the name of the alias, so it takes that
			// name as the key. The target keeps its tag under its own ID.
			name: "decorator of a user alias",
			tags: explicit,
			services: map[string]di.Service{
				"users":         users(handlerTag),
				"api.users":     {Alias: "users"},
				"api.users.log": decorator("api.users", 0, handlerTag),
			},
			wantContains: []string{
				`if !yield("api.users", arg1_api_users_log) {`,
				`if !yield("users", arg2_users) {`,
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			services := map[string]di.Service{"registry": registry}
			maps.Copy(services, tt.services)
			cfg := &di.Config{Tags: tt.tags, Services: services}
			assertCodegen(t, cfg, tt.wantContains, tt.wantNotContains, nil)
		})
	}
}

func TestDeclaredTagElementType(t *testing.T) {
	const ref = "github.com/gendi-org/gendi/generator/testdata/generics.Ref"
	for _, tt := range []struct {
		name, elem, wantError string
	}{
		{"nil", "nil", "nil is not a type"},
		{"constraint", "comparable", "comparable is a type constraint"},
		{"invalid key", "map[[]int]string", "invalid map key type []int"},
		{"negative length", "[-1]int", "invalid array length -1"},
		{"generic alias", ref, "generic type " + ref + " requires 1 type argument(s)"},
		{"alias instance", ref + "[int]", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &di.Config{
				Tags: map[string]di.Tag{
					"part": {ElementType: tt.elem, Public: true, SourceLoc: srcloc.NewLocation("gendi.yaml", 3, 17)},
				},
				Services: map[string]di.Service{
					"item": {Constructor: di.Constructor{Func: "github.com/gendi-org/gendi/generator/testdata/app.NewHandlerA"}},
				},
			}
			if tt.wantError != "" {
				assertCodegen(t, cfg, nil, nil, []string{`gendi.yaml:3:17: tag "part" element_type: ` + tt.wantError})
				return
			}
			assertCodegen(t, cfg, []string{"iter.Seq2[string, generics.Ref[int]]"}, nil, nil)
		})
	}
}

func TestKeyedTaggedCodegen(t *testing.T) {
	const appPkg = "github.com/gendi-org/gendi/generator/testdata/app"

	handlers := func(aAttrs map[string]any) map[string]di.Service {
		return map[string]di.Service{
			"a": {
				Constructor: di.Constructor{Func: appPkg + ".NewHandlerA"},
				Tags:        []di.ServiceTag{{Name: "handler", Attributes: aAttrs}},
			},
			"b": {
				Constructor: di.Constructor{Func: appPkg + ".NewHandlerB"},
				Tags:        []di.ServiceTag{{Name: "handler"}},
			},
		}
	}
	withConsumer := func(services map[string]di.Service, id, fn string, args ...di.Argument) map[string]di.Service {
		services[id] = di.Service{Constructor: di.Constructor{Func: appPkg + fn, Args: args}, Public: true}
		return services
	}
	tagged := di.Argument{Kind: di.ArgTagged, Value: "handler"}
	handlerTag := map[string]di.Tag{"handler": {ElementType: appPkg + ".Handler"}}

	for _, tt := range []struct {
		name            string
		cfg             *di.Config
		wantContains    []string
		wantNotContains []string
		wantErrContains []string
	}{
		{
			name: "map consumer collects the sequence",
			cfg: &di.Config{
				Tags:     handlerTag,
				Services: withConsumer(handlers(map[string]any{"id": "first"}), "registry", ".NewHandlerRegistry", tagged),
			},
			wantContains: []string{
				`if !yield("first", arg1_a) {`,
				"arg0_tagged_handler, err := c.getTaggedWithHandler()",
				"return app.NewHandlerRegistry(maps.Collect(arg0_tagged_handler)), nil",
			},
			wantNotContains: []string{"stdlib", "MakeSeq2"},
		},
		{
			name: "sequence consumer gets a function literal",
			cfg: &di.Config{
				Tags:     handlerTag,
				Services: withConsumer(handlers(nil), "registry", ".NewHandlerSequenceRegistry", tagged),
			},
			wantContains: []string{
				"func (c *Container) buildTaggedWithHandler() (iter.Seq2[string, app.Handler], error)",
				`if !yield("a", arg1_a) {`,
				`if !yield("b", arg2_b) {`,
			},
			wantNotContains: []string{"stdlib", "MakeSeq2", "GetTaggedWithHandler"},
		},
		{
			name: "empty sequence",
			cfg: &di.Config{
				Tags: handlerTag,
				Services: map[string]di.Service{
					"registry": {
						Constructor: di.Constructor{Func: appPkg + ".NewHandlerSequenceRegistry", Args: []di.Argument{tagged}},
						Public:      true,
					},
				},
			},
			wantContains: []string{"return func(yield func(string, app.Handler) bool) {}, nil"},
		},
		{
			name: "duplicate key",
			cfg: &di.Config{
				Tags:     handlerTag,
				Services: withConsumer(handlers(map[string]any{"id": "b"}), "registry", ".NewHandlerRegistry", tagged),
			},
			wantErrContains: []string{`tag "handler": services "a" and "b" have the same key "b"`},
		},
		{
			name: "one service under two keys",
			cfg: &di.Config{
				Tags: handlerTag,
				Services: withConsumer(map[string]di.Service{
					"a": {
						Constructor: di.Constructor{Func: appPkg + ".NewHandlerA"},
						Tags: []di.ServiceTag{
							{Name: "handler", Attributes: map[string]any{"id": "/users"}},
							{Name: "handler", Attributes: map[string]any{"id": "/members"}},
						},
					},
				}, "registry", ".NewHandlerRegistry", tagged),
			},
			// Entries of one service are ordered by key.
			wantContains: []string{
				`if !yield("/members", arg1_a) {`,
				`if !yield("/users", arg2_a) {`,
			},
		},
		{
			name: "one service with the same key in two entries",
			cfg: &di.Config{
				Tags: handlerTag,
				Services: withConsumer(map[string]di.Service{
					"a": {
						Constructor: di.Constructor{Func: appPkg + ".NewHandlerA"},
						Tags: []di.ServiceTag{
							{Name: "handler", Attributes: map[string]any{"id": "/users"}},
							{Name: "handler", Attributes: map[string]any{"id": "/users"}},
						},
					},
				}, "registry", ".NewHandlerRegistry", tagged),
			},
			wantErrContains: []string{`tag "handler": service "a" has the same key "/users" in two entries`},
		},
		{
			name: "duplicate key of a public tag",
			cfg: &di.Config{
				Tags:     map[string]di.Tag{"handler": {ElementType: appPkg + ".Handler", Public: true}},
				Services: handlers(map[string]any{"id": "b"}),
			},
			wantErrContains: []string{`have the same key "b"`},
		},
		{
			name: "duplicate key does not stop a slice consumer",
			cfg: &di.Config{
				Tags: handlerTag,
				Services: withConsumer(handlers(map[string]any{"id": "b"}), "server", ".NewServer",
					di.Argument{Kind: di.ArgTagged, Value: "handler", Spread: true}),
			},
			wantContains: []string{"return app.NewServer(arg0_tagged_handler...), nil"},
		},
		{
			name: "named sequence type gets a conversion",
			cfg: &di.Config{
				Tags:     handlerTag,
				Services: withConsumer(handlers(nil), "registry", ".NewHandlerSeqRegistry", tagged),
			},
			wantContains: []string{
				"return app.NewHandlerSeqRegistry((func(yield func(string, app.Handler) bool))(arg0_tagged_handler)), nil",
			},
		},
		{
			name: "id is not a string",
			cfg: &di.Config{
				Tags:     handlerTag,
				Services: withConsumer(handlers(map[string]any{"id": uint64(5)}), "server", ".NewServer"),
			},
			wantErrContains: []string{`service "a": tag "handler": attribute "id" must be a non-empty string, got 5`},
		},
		{
			name: "id is empty",
			cfg: &di.Config{
				Tags:     handlerTag,
				Services: withConsumer(handlers(map[string]any{"id": ""}), "server", ".NewServer"),
			},
			wantErrContains: []string{`attribute "id" must be a non-empty string, got ""`},
		},
		{
			name: "id is null",
			cfg: &di.Config{
				Tags:     handlerTag,
				Services: withConsumer(handlers(map[string]any{"id": nil}), "server", ".NewServer"),
			},
			wantErrContains: []string{`attribute "id" must be a non-empty string, got null`},
		},
		{
			name: "sort_by id",
			cfg: &di.Config{
				Tags:     map[string]di.Tag{"handler": {ElementType: appPkg + ".Handler", SortBy: "id"}},
				Services: withConsumer(handlers(nil), "server", ".NewServer"),
			},
			wantErrContains: []string{`tag "handler" sort_by cannot use the reserved attribute "id"`},
		},
		{
			name: "map does not convert the element type",
			cfg: &di.Config{
				Tags: map[string]di.Tag{"handler": {ElementType: "*" + appPkg + ".HandlerA"}},
				Services: withConsumer(map[string]di.Service{
					"a": handlers(nil)["a"],
				}, "registry", ".NewHandlerRegistry", tagged),
			},
			wantErrContains: []string{
				`service "registry" arg[0]: tag "handler": element type *github.com/gendi-org/gendi/generator/testdata/app.HandlerA must be identical to github.com/gendi-org/gendi/generator/testdata/app.Handler: a map or a sequence does not convert its elements`,
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assertCodegen(t, tt.cfg, tt.wantContains, tt.wantNotContains, tt.wantErrContains)
		})
	}
}

func TestTaggedElementTypeInference(t *testing.T) {
	const appPkg = "github.com/gendi-org/gendi/generator/testdata/app"
	consumer := func(name string, spread bool) di.Service {
		return di.Service{
			Constructor: di.Constructor{
				Func: appPkg + "." + name,
				Args: []di.Argument{{Kind: di.ArgTagged, Value: "handler", Spread: spread}},
			},
			Public: true,
		}
	}

	for _, tt := range []struct {
		name      string
		concrete  string
		other     string
		spread    bool
		wantError string
	}{
		{name: "slice", concrete: "NewHandlerSlice", other: "NewHandlerList"},
		{name: "map", concrete: "NewHandlerMap", other: "NewHandlerList"},
		{name: "sequence", concrete: "NewHandlerSequence", other: "NewHandlerList"},
		{name: "spread", concrete: "NewHandlerSlice", other: "NewServer", spread: true},
		{
			name:      "map and sequence require different types",
			concrete:  "NewHandlerMap",
			other:     "NewHandlerSequenceRegistry",
			wantError: "iter.Seq2[string, " + appPkg + ".Handler]",
		},
		{
			name:      "map cannot supply the concrete slice",
			concrete:  "NewHandlerSlice",
			other:     "NewHandlerRegistry",
			wantError: "map[string]" + appPkg + ".Handler",
		},
	} {
		for _, id := range []string{"first", "last"} {
			t.Run(tt.name+"/"+id, func(t *testing.T) {
				cfg := &di.Config{Services: map[string]di.Service{
					"handler": {
						Constructor: di.Constructor{Func: appPkg + ".NewHandlerA"},
						Tags:        []di.ServiceTag{{Name: "handler"}},
					},
					id:          consumer(tt.concrete, false),
					"interface": consumer(tt.other, tt.spread),
				}}
				if tt.wantError != "" {
					assertCodegen(t, cfg, nil, nil, []string{
						`tag "handler": cannot infer element_type`,
						`service "` + id + `" arg[0]`, "*" + appPkg + ".HandlerA",
						`service "interface" arg[0]`, tt.wantError,
					})
					return
				}
				assertCodegen(t, cfg, []string{
					"iter.Seq2[string, *app.HandlerA]",
					"arg0_tagged_handler := []app.Handler{}",
				}, []string{"localHandler"}, nil)
			})
		}
	}
}

func TestTaggedServiceReturnType(t *testing.T) {
	const app = "github.com/gendi-org/gendi/generator/testdata/app"
	for _, tt := range []struct {
		name, elem                               string
		public                                   bool
		wantContains, wantNotContains, wantError []string
	}{
		{
			name: "identical alias", elem: app + ".Record", public: true,
			wantContains: []string{"getRecord() (app.Record, error)"},
		},
		{
			name: "wider interface", elem: "any", public: true,
			wantError: []string{`gendi.yaml:5:3: service "record": the output package cannot name return type struct{id int}`},
		},
		{
			name: "unused service", elem: "any",
			wantNotContains: []string{"NewPrivateRecord"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &di.Config{
				Tags: map[string]di.Tag{
					"part": {ElementType: tt.elem, Public: tt.public},
				},
				Services: map[string]di.Service{
					"record": {
						Constructor: di.Constructor{Func: app + ".NewPrivateRecord"},
						Tags:        []di.ServiceTag{{Name: "marker"}, {Name: "part"}},
						SourceLoc:   srcloc.NewLocation("gendi.yaml", 5, 3),
					},
					"other": {Constructor: di.Constructor{Func: app + ".NewA"}, Public: true},
				},
			}
			assertCodegen(t, cfg, tt.wantContains, tt.wantNotContains, tt.wantError)
		})
	}
}

func TestInaccessibleArgumentType(t *testing.T) {
	const app = "github.com/gendi-org/gendi/generator/testdata/app"
	tagged := di.Argument{Kind: di.ArgTagged, Value: "part"}
	declared := map[string]di.Tag{"part": {ElementType: "*" + app + ".HandlerA"}}
	for _, tt := range []struct {
		name, constructor, wantError string
		tags                         map[string]di.Tag
		arg                          di.Argument
	}{
		{
			name: "private field", constructor: "NewPrivateRecords", arg: tagged,
			wantError: `tag "part": the output package cannot name element type struct{id int}`,
		},
		{
			name: "private method", constructor: "NewPrivateMethods", arg: tagged,
			wantError: `tag "part": the output package cannot name element type interface{handle()}`,
		},
		{
			name: "private interface of a declared tag", constructor: "NewHiddenHandlers", arg: tagged, tags: declared,
			wantError: `tag "part": the output package cannot name element type ` + app + ".hiddenHandler",
		},
		{
			name: "slice of a service", constructor: "NewHiddenHandlers", arg: di.Argument{Kind: di.ArgServiceRef, Value: "handlers"},
			wantError: "the output package cannot name slice type []" + app + ".hiddenHandler",
		},
		{
			name: "parameter", constructor: "NewNamedGroup", arg: di.Argument{Kind: di.ArgParam, Value: "name"},
			wantError: "the output package cannot name parameter type " + app + ".hiddenName",
		},
	} {
		for _, public := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/public=%t", tt.name, public), func(t *testing.T) {
				tt.arg.SourceLoc = srcloc.NewLocation("gendi.yaml", 6, 14)
				cfg := &di.Config{
					Tags:       tt.tags,
					Parameters: map[string]di.Parameter{"name": {Value: di.NewStringLiteral("a")}},
					Services: map[string]di.Service{
						"handlers": {Constructor: di.Constructor{Func: app + ".NewHandlers"}},
						"consumer": {
							Constructor: di.Constructor{Func: app + "." + tt.constructor, Args: []di.Argument{tt.arg}},
							Public:      public,
						},
						"other": {Constructor: di.Constructor{Func: app + ".NewA"}, Public: true},
					},
				}
				if public {
					assertCodegen(t, cfg, nil, nil, []string{`gendi.yaml:6:14: service "consumer" arg[0]: ` + tt.wantError})
					return
				}
				assertCodegen(t, cfg, []string{"GetOther()"}, []string{tt.constructor}, nil)
			})
		}
	}
}

func TestInaccessiblePublicTag(t *testing.T) {
	const app = "github.com/gendi-org/gendi/generator/testdata/app"
	cfg := &di.Config{
		Tags: map[string]di.Tag{
			"part": {ElementType: app + ".hiddenHandler", Public: true, SourceLoc: srcloc.NewLocation("gendi.yaml", 3, 5)},
		},
		Services: map[string]di.Service{"other": {Constructor: di.Constructor{Func: app + ".NewA"}, Public: true}},
	}
	assertCodegen(t, cfg, nil, nil, []string{
		`gendi.yaml:3:5: tag "part": the output package cannot name element type ` + app + ".hiddenHandler",
	})
}

func TestTaggedFunctionType(t *testing.T) {
	const appPkg = "github.com/gendi-org/gendi/generator/testdata/app"
	for _, constructor := range []string{"NewCallbackSlice", "NewCallbackMap", "NewCallbackSequence"} {
		t.Run(constructor, func(t *testing.T) {
			cfg := &di.Config{Services: map[string]di.Service{
				"callback": {
					Constructor: di.Constructor{Func: appPkg + ".NewCallback"},
					Tags:        []di.ServiceTag{{Name: "callback"}},
				},
				"group": {
					Constructor: di.Constructor{
						Func: appPkg + "." + constructor,
						Args: []di.Argument{{Kind: di.ArgTagged, Value: "callback"}},
					},
					Public: true,
				},
			}}
			assertCodegen(t, cfg, []string{"iter.Seq2[string, func()]", "return app." + constructor + "("}, nil, nil)
		})
	}
}

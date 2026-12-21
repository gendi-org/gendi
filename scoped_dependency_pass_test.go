package di

import (
	"errors"
	"reflect"
	"testing"

	"github.com/gendi-org/gendi/srcloc"
)

func TestScopedDependencyPass(t *testing.T) {
	loc := func(line int) *srcloc.Location { return srcloc.NewLocation("gendi.yaml", line, 7) }
	depArg := Argument{Kind: ArgServiceRef, Value: "dep"}
	otherArg := Argument{Kind: ArgServiceRef, Value: "other"}
	tagged := func(attrs map[string]any, tagLoc *srcloc.Location, args ...Argument) Service {
		return Service{
			Constructor: Constructor{Func: "app.New", Args: args},
			Tags:        []ServiceTag{{Name: "scope", Attributes: attrs, SourceLoc: tagLoc}},
			SourceLoc:   loc(2),
		}
	}
	scoped := func(value string) Service {
		return Service{Constructor: Constructor{
			Method: "@dep.For",
			Args:   []Argument{{Kind: ArgLiteral, Literal: NewStringLiteral(value)}},
		}}
	}

	tests := []struct {
		name     string
		services map[string]Service
		// wantServices holds the expected services, without SourceLoc and Tags.
		wantServices map[string]Service
		// wantLoc maps a service ID to the line of the SourceLoc it must have.
		wantLoc  map[string]int
		wantErr  string
		wantLine int
	}{
		{
			name: "replaces the dependency and keeps other arguments",
			services: map[string]Service{
				"repo": tagged(map[string]any{"name": "db"}, loc(5), depArg, otherArg, depArg),
			},
			wantServices: map[string]Service{
				"repo": {Constructor: Constructor{
					Func: "app.New",
					Args: []Argument{
						{Kind: ArgServiceRef, Value: "repo.scoped"},
						otherArg,
						{Kind: ArgServiceRef, Value: "repo.scoped"},
					},
				}},
				"repo.scoped": scoped("db"),
			},
			wantLoc: map[string]int{"repo.scoped": 5},
		},
		{
			name: "keeps the spread when it replaces a service reference",
			services: map[string]Service{
				"repo": tagged(map[string]any{"name": "db"}, loc(5), Argument{Kind: ArgServiceRef, Value: "dep", Spread: true}),
			},
			wantServices: map[string]Service{
				"repo": {Constructor: Constructor{
					Func: "app.New",
					Args: []Argument{{Kind: ArgServiceRef, Value: "repo.scoped", Spread: true}},
				}},
				"repo.scoped": scoped("db"),
			},
			wantLoc: map[string]int{"repo.scoped": 5},
		},
		{
			name: "gives each tagged service its own variant",
			services: map[string]Service{
				"a": tagged(map[string]any{"name": "first"}, loc(5), depArg),
				"b": tagged(map[string]any{"name": "second"}, loc(9), depArg),
			},
			wantServices: map[string]Service{
				"a":        {Constructor: Constructor{Func: "app.New", Args: []Argument{{Kind: ArgServiceRef, Value: "a.scoped"}}}},
				"a.scoped": scoped("first"),
				"b":        {Constructor: Constructor{Func: "app.New", Args: []Argument{{Kind: ArgServiceRef, Value: "b.scoped"}}}},
				"b.scoped": scoped("second"),
			},
			wantLoc: map[string]int{"a.scoped": 5, "b.scoped": 9},
		},
		{
			name: "takes the location of the service when the tag has none",
			services: map[string]Service{
				"repo": tagged(map[string]any{"name": "db"}, nil, depArg),
			},
			wantServices: map[string]Service{
				"repo":        {Constructor: Constructor{Func: "app.New", Args: []Argument{{Kind: ArgServiceRef, Value: "repo.scoped"}}}},
				"repo.scoped": scoped("db"),
			},
			wantLoc: map[string]int{"repo.scoped": 2},
		},
		{
			name: "ignores a tag without the attribute",
			services: map[string]Service{
				"repo": tagged(map[string]any{}, loc(5), depArg),
			},
			wantServices: map[string]Service{
				"repo": {Constructor: Constructor{Func: "app.New", Args: []Argument{depArg}}},
			},
		},
		{
			name: "ignores a service without the tag",
			services: map[string]Service{
				"repo": {Constructor: Constructor{Func: "app.New", Args: []Argument{depArg}}},
			},
			wantServices: map[string]Service{
				"repo": {Constructor: Constructor{Func: "app.New", Args: []Argument{depArg}}},
			},
		},
		{
			name: "rejects a value that is not a string",
			services: map[string]Service{
				"repo": tagged(map[string]any{"name": 5}, loc(5), depArg),
			},
			wantErr:  `service "repo": the attribute "name" of the scope tag must be a string, got int`,
			wantLine: 5,
		},
		{
			name: "rejects a declared service with the new ID",
			services: map[string]Service{
				"repo":        tagged(map[string]any{"name": "db"}, loc(5), depArg),
				"repo.scoped": {Constructor: Constructor{Func: "app.NewScoped"}, SourceLoc: loc(9)},
			},
			wantErr:  `service "repo": the scope tag adds the service "repo.scoped", but the config already has a service with this ID`,
			wantLine: 5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pass := &ScopedDependencyPass{
				PassName:   "scope",
				Tag:        "scope",
				Attribute:  "name",
				Dependency: "dep",
				Suffix:     ".scoped",
				Build: func(dependency, value string) Constructor {
					return Constructor{
						Method: "@" + dependency + ".For",
						Args:   []Argument{{Kind: ArgLiteral, Literal: NewStringLiteral(value)}},
					}
				},
			}

			got, err := pass.Process(&Config{Services: tt.services})
			if tt.wantErr != "" {
				var locErr *srcloc.Error
				if !errors.As(err, &locErr) || locErr.Loc == nil {
					t.Fatalf("expected located error %q, got %v", tt.wantErr, err)
				}
				if locErr.Message != tt.wantErr {
					t.Errorf("message = %q, want %q", locErr.Message, tt.wantErr)
				}
				if locErr.Loc.Line != tt.wantLine {
					t.Errorf("line = %d, want %d", locErr.Loc.Line, tt.wantLine)
				}
				return
			}
			if err != nil {
				t.Fatalf("process: %v", err)
			}

			for id, line := range tt.wantLoc {
				if l := got.Services[id].SourceLoc; l == nil || l.Line != line {
					t.Errorf("service %q: SourceLoc = %v, want line %d", id, l, line)
				}
			}
			for id, svc := range got.Services {
				svc.SourceLoc = nil
				svc.Tags = nil
				got.Services[id] = svc
			}
			if !reflect.DeepEqual(got.Services, tt.wantServices) {
				t.Errorf("services:\n got: %#v\nwant: %#v", got.Services, tt.wantServices)
			}
		})
	}
}

func TestScopedDependencyPassRejectsMissingFields(t *testing.T) {
	build := func(string, string) Constructor { return Constructor{Func: "app.NewScoped"} }

	tests := []struct {
		name    string
		pass    ScopedDependencyPass
		wantErr string
	}{
		{
			name:    "zero value",
			pass:    ScopedDependencyPass{},
			wantErr: "the pass has no Tag",
		},
		{
			name:    "no attribute",
			pass:    ScopedDependencyPass{Tag: "scope", Dependency: "dep", Build: build},
			wantErr: "the pass has no Attribute",
		},
		{
			name:    "no dependency",
			pass:    ScopedDependencyPass{Tag: "scope", Attribute: "name", Build: build},
			wantErr: "the pass has no Dependency",
		},
		{
			name:    "no build",
			pass:    ScopedDependencyPass{Tag: "scope", Attribute: "name", Dependency: "dep"},
			wantErr: "the pass has no Build",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The config has no service: the pass must fail before it reads one.
			_, err := tt.pass.Process(&Config{Services: map[string]Service{}})
			if err == nil || err.Error() != tt.wantErr {
				t.Errorf("error = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestScopedDependencyPassKeepsSharedArguments(t *testing.T) {
	args := []Argument{{Kind: ArgServiceRef, Value: "dep"}}
	cfg := &Config{Services: map[string]Service{
		"repo": {
			Constructor: Constructor{Func: "app.New", Args: args},
			Tags:        []ServiceTag{{Name: "scope", Attributes: map[string]any{"name": "db"}}},
		},
		"plain": {Constructor: Constructor{Func: "app.New", Args: args}},
	}}
	pass := &ScopedDependencyPass{
		PassName: "scope", Tag: "scope", Attribute: "name", Dependency: "dep", Suffix: ".scoped",
		Build: func(string, string) Constructor { return Constructor{Func: "app.NewScoped"} },
	}

	got, err := pass.Process(cfg)
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if v := got.Services["plain"].Constructor.Args[0].Value; v != "dep" {
		t.Errorf("the argument of the untagged service = %q, want %q", v, "dep")
	}
}

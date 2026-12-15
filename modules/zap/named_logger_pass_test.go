package zap

import (
	"errors"
	"reflect"
	"testing"

	di "github.com/gendi-org/gendi"
	"github.com/gendi-org/gendi/srcloc"
)

func TestNewNamedLoggerPass(t *testing.T) {
	loc := srcloc.NewLocation("gendi.yaml", 5, 7)
	loggerArg := di.Argument{Kind: di.ArgServiceRef, Value: "logger"}
	tagged := func(tagName string, attrs map[string]any) di.Service {
		return di.Service{
			Constructor: di.Constructor{Func: "app.New", Args: []di.Argument{loggerArg}},
			Tags:        []di.ServiceTag{{Name: tagName, Attributes: attrs, SourceLoc: loc}},
		}
	}

	tests := []struct {
		name     string
		services map[string]di.Service
		// wantServices holds the expected services, without SourceLoc and Tags.
		wantServices map[string]di.Service
		wantErr      string
	}{
		{
			name:     "adds a named logger",
			services: map[string]di.Service{"repo": tagged("logger", map[string]any{"channel": "db"})},
			wantServices: map[string]di.Service{
				"repo": {Constructor: di.Constructor{
					Func: "app.New",
					Args: []di.Argument{{Kind: di.ArgServiceRef, Value: "repo.logger"}},
				}},
				"repo.logger": {Constructor: di.Constructor{
					Method: "@logger.Named",
					Args:   []di.Argument{{Kind: di.ArgLiteral, Literal: di.NewStringLiteral("db")}},
				}},
			},
		},
		{
			name:     "ignores another tag",
			services: map[string]di.Service{"repo": tagged("zap", map[string]any{"channel": "db"})},
			wantServices: map[string]di.Service{
				"repo": {Constructor: di.Constructor{Func: "app.New", Args: []di.Argument{loggerArg}}},
			},
		},
		{
			name: "rejects a declared named logger",
			services: map[string]di.Service{
				"repo":        tagged("logger", map[string]any{"channel": "db"}),
				"repo.logger": {Constructor: di.Constructor{Func: "app.NewLogger"}},
			},
			wantErr: `service "repo": the logger tag adds the service "repo.logger", but the config already has a service with this ID`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewNamedLoggerPass().Process(&di.Config{Services: tt.services})
			if tt.wantErr != "" {
				var locErr *srcloc.Error
				if !errors.As(err, &locErr) {
					t.Fatalf("expected located error %q, got %v", tt.wantErr, err)
				}
				if locErr.Message != tt.wantErr {
					t.Errorf("message = %q, want %q", locErr.Message, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("process: %v", err)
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

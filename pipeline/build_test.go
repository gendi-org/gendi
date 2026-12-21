package pipeline

import (
	"testing"

	di "github.com/gendi-org/gendi"
)

func TestCollectPackagePaths(t *testing.T) {
	tests := []struct {
		name     string
		services map[string]di.Service
		want     map[string]bool
	}{
		{
			name: "service spread does not need stdlib",
			services: map[string]di.Service{
				"parts": {Constructor: di.Constructor{Func: "os.Environ"}},
				"value": {Constructor: di.Constructor{
					Func: "path.Join",
					Args: []di.Argument{{Kind: di.ArgServiceRef, Value: "parts", Spread: true}},
				}},
			},
			want: map[string]bool{"os": true, "path": true},
		},
		{
			name: "type args from other packages",
			services: map[string]di.Service{
				"events": {
					Constructor: di.Constructor{
						Func: "github.com/utils.NewChan[github.com/events.Event]",
					},
				},
				"map_svc": {
					Constructor: di.Constructor{
						Func: "github.com/utils.NewMap[string, github.com/models.User]",
					},
				},
				"nested": {
					Constructor: di.Constructor{
						Func: "github.com/utils.NewSlice[chan github.com/msgs.Message]",
					},
				},
			},
			want: map[string]bool{
				"github.com/utils":  true,
				"github.com/events": true,
				"github.com/models": true,
				"github.com/msgs":   true,
			},
		},
		{
			name: "generic types in type field",
			services: map[string]di.Service{
				"pool": {
					// Generic type in Type field with type argument from different package
					Type: "*github.com/containers.Pool[github.com/models.User]",
					Constructor: di.Constructor{
						Func: "github.com/containers.NewPool[github.com/models.User]",
					},
				},
				"nested": {
					// Nested generic type
					Type: "github.com/outer.Box[github.com/inner.Item[github.com/deep.Value]]",
					Constructor: di.Constructor{
						Func: "github.com/outer.NewBox[github.com/inner.Item[github.com/deep.Value]]",
					},
				},
			},
			want: map[string]bool{
				"github.com/containers": true,
				"github.com/models":     true,
				"github.com/outer":      true,
				"github.com/inner":      true,
				"github.com/deep":       true,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &di.Config{Services: tt.services}

			refreshPackages(cfg)
			paths, _ := collectPackagePaths(cfg)

			expected := make(map[string]bool, len(tt.want))
			for p := range tt.want {
				expected[p] = true
			}
			for _, p := range paths {
				if !expected[p] {
					t.Errorf("unexpected package: %s", p)
				}
				delete(expected, p)
			}
			for p := range expected {
				t.Errorf("missing expected package: %s", p)
			}
		})
	}
}

package yaml

import (
	"errors"
	"fmt"
	"strings"

	di "github.com/gendi-org/gendi"
)

// ParseArgumentString parses a string argument before the loader resolves $this.
func ParseArgumentString(s string) (di.Argument, error) {
	value, spread := strings.CutPrefix(s, "!spread:")
	arg := di.Argument{Spread: spread}
	switch {
	case spread && value == "":
		return di.Argument{}, fmt.Errorf("invalid argument %q: missing value after the %q prefix", s, s)
	case strings.HasPrefix(value, "!spread:"):
		return di.Argument{}, errors.New("!spread: nested spread is not allowed")
	case value == "@.inner":
		arg.Kind, arg.Value = di.ArgInner, value
	case len(value) > 1 && value[0] == '@':
		arg.Kind, arg.Value = di.ArgServiceRef, value[1:]
	case len(value) > 2 && value[0] == '%' && value[len(value)-1] == '%':
		arg.Kind, arg.Value = di.ArgParam, value[1:len(value)-1]
	case strings.HasPrefix(value, "!tagged:") && len(value) > len("!tagged:"):
		arg.Kind, arg.Value = di.ArgTagged, value[len("!tagged:"):]
	case strings.HasPrefix(value, "!go:") && len(value) > len("!go:"):
		arg.Kind, arg.Value = di.ArgGoRef, value[len("!go:"):]
	case strings.HasPrefix(value, "!field:@") && len(value) > len("!field:@"):
		arg.Kind, arg.Value = di.ArgFieldAccessService, value[len("!field:@"):]
	case strings.HasPrefix(value, "!field:!go:") && len(value) > len("!field:!go:"):
		arg.Kind, arg.Value = di.ArgFieldAccessGo, value[len("!field:!go:"):]
	case strings.HasPrefix(value, "!field:"):
		return di.Argument{}, fmt.Errorf("invalid argument %q: !field: must be followed by @service.Field or !go:pkg.Symbol.Field", s)
	case strings.HasPrefix(value, "!tagged:"), strings.HasPrefix(value, "!go:"):
		return di.Argument{}, fmt.Errorf("invalid argument %q: missing value after the %q prefix", s, value)
	default:
		arg.Kind, arg.Literal = di.ArgLiteral, di.NewStringLiteral(value)
	}
	return arg, nil
}

// IsServiceAlias checks if a string indicates a service alias (starts with @).
func IsServiceAlias(ref string) bool {
	return len(ref) > 1 && ref[0] == '@'
}

// ParseServiceAlias extracts the service ID from an alias string (removes @ prefix).
func ParseServiceAlias(ref string) string {
	return ref[1:]
}

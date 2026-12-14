package yaml

import (
	"errors"

	yamllib "github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	yamlparser "github.com/goccy/go-yaml/parser"

	"github.com/gendi-org/gendi/srcloc"
)

// Format returns src in the canonical layout of a GenDI config. file is the
// path that errors report.
//
// Format changes only the layout. The result must decode to the same value as
// src and keep each comment of src. If it does not, Format returns an error
// and no text. A file with no YAML content comes back unchanged.
func Format(file string, src []byte) ([]byte, error) {
	parsed, err := yamlparser.ParseBytes(src, yamlparser.ParseComments)
	if err != nil {
		if ye, ok := errors.AsType[yamllib.Error](err); ok {
			var loc *srcloc.Location
			if tok := ye.GetToken(); tok != nil && tok.Position != nil {
				loc = srcloc.NewLocation(file, tok.Position.Line, tok.Position.Column)
			}
			return nil, srcloc.Errorf(loc, "%s", ye.GetMessage())
		}
		return nil, srcloc.AddContext(err, "parse %s", file)
	}

	var body ast.Node
	for _, doc := range parsed.Docs {
		// A document of comments only has no content.
		if _, ok := doc.Body.(*ast.CommentGroupNode); doc.Body == nil || ok {
			continue
		}
		if body != nil {
			return nil, srcloc.Errorf(newLocation(file, doc.Body), "config has more than one YAML document")
		}
		body = doc.Body
	}
	if body == nil {
		return src, nil
	}
	root, ok := body.(*ast.MappingNode)
	if !ok || len(root.Values) == 0 {
		return nil, srcloc.Errorf(newLocation(file, body), "the root of a config must be a mapping")
	}

	return newFormatter(file, src, root).format()
}

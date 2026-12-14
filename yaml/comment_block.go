package yaml

import "github.com/goccy/go-yaml/ast"

// commentBlock holds comment lines that have no blank line between them.
type commentBlock struct {
	comments []*ast.CommentNode
	// detached is true when a blank line follows the block in the source.
	detached bool
}

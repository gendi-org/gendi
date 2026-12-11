package yaml

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	yamllib "github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/lexer"
	yamlparser "github.com/goccy/go-yaml/parser"
	"github.com/goccy/go-yaml/token"

	"github.com/gendi-org/gendi/srcloc"
)

// formatter writes the canonical text of one config. Format describes the
// contract.
type formatter struct {
	// file is the path that errors report.
	file string
	// src holds the source lines. Line n of the source is src[n-1].
	src []string
	// doc is the root mapping of the source.
	doc *ast.MappingNode

	out strings.Builder
	// blankLast is true when the last line written is blank.
	blankLast bool
	// dash is true when the next line starts a sequence item. The line then
	// gets "- " in place of the last two spaces of its indent.
	dash bool
}

func newFormatter(file string, src []byte, doc *ast.MappingNode) *formatter {
	return &formatter{file: file, src: strings.Split(string(src), "\n"), doc: doc}
}

func (f *formatter) line(indent int, text string) {
	pad := strings.Repeat(" ", indent)
	if f.dash {
		pad = strings.Repeat(" ", indent-2) + "- "
		f.dash = false
	}
	f.out.WriteString(strings.TrimRight(pad+text, " ") + "\n")
	f.blankLast = false
}

// blank writes a blank line. It writes no blank line at the start of the
// file and no two blank lines one after the other.
func (f *formatter) blank() {
	if f.out.Len() == 0 || f.blankLast {
		return
	}
	f.out.WriteString("\n")
	f.blankLast = true
}

// blankAt reports whether the source line is blank.
func (f *formatter) blankAt(line int) bool {
	return line >= 1 && line <= len(f.src) && strings.TrimSpace(f.src[line-1]) == ""
}

func (f *formatter) keyLine(e *ast.MappingValueNode) int {
	return e.Key.GetToken().Position.Line
}

// firstLine returns the source line where the entry starts: the line of its
// first head comment, or the line of its key.
func (f *formatter) firstLine(e *ast.MappingValueNode) int {
	line := f.keyLine(e)
	if g := e.GetComment(); g != nil && len(g.Comments) > 0 {
		line = min(line, g.Comments[0].Token.Position.Line)
	}
	return line
}

// separated reports whether a blank line goes before an item of a mapping or
// a sequence of scope sc that starts at the source line. A blank line always
// separates the entries of the root and of services. No blank line separates
// the parts of one service. The other entries keep the blank line of the
// source.
func (f *formatter) separated(sc formatScope, line int) bool {
	switch {
	case sc.section == sectionRoot || sc.section == sectionServices:
		return true
	case sc.service:
		return false
	}
	return f.blankAt(line - 1)
}

// blocks returns the comments of g that are on the lines after the line
// open and before the line before, as blocks.
func (f *formatter) blocks(g *ast.CommentGroupNode, open, before int) []commentBlock {
	if g == nil {
		return nil
	}
	var blocks []commentBlock
	last := 0
	for _, c := range g.Comments {
		line := c.Token.Position.Line
		if line <= open || line >= before {
			continue
		}
		if len(blocks) == 0 || line != last+1 {
			blocks = append(blocks, commentBlock{})
		}
		b := &blocks[len(blocks)-1]
		b.comments = append(b.comments, c)
		last = line
	}
	for i := range blocks {
		cs := blocks[i].comments
		blocks[i].detached = f.blankAt(cs[len(cs)-1].Token.Position.Line + 1)
	}
	return blocks
}

func (f *formatter) comments(blocks []commentBlock, indent int) {
	for _, b := range blocks {
		for _, c := range b.comments {
			f.line(indent, "#"+c.Token.Value)
		}
		if b.detached {
			f.blank()
		}
	}
}

// trailing returns the comment of g that is on the source line, with the two
// spaces that go before it.
func (f *formatter) trailing(g *ast.CommentGroupNode, line int) string {
	if g == nil {
		return ""
	}
	var b strings.Builder
	for _, c := range g.Comments {
		if c.Token.Position.Line == line {
			b.WriteString("  #" + c.Token.Value)
		}
	}
	return b.String()
}

// foot writes the comments that come after the last item of a mapping or a
// sequence.
func (f *formatter) foot(g *ast.CommentGroupNode, indent int) {
	if g == nil || len(g.Comments) == 0 {
		return
	}
	if f.blankAt(g.Comments[0].Token.Position.Line - 1) {
		f.blank()
	}
	f.comments(f.blocks(g, 0, math.MaxInt), indent)
}

// peel returns the anchor and the tag of n as text, and the node under them.
func (f *formatter) peel(n ast.Node) (string, ast.Node) {
	var props []string
	for {
		switch p := n.(type) {
		case *ast.AnchorNode:
			props = append(props, "&"+p.Name.GetToken().Value)
			n = p.Value
		case *ast.TagNode:
			props = append(props, p.Start.Value)
			n = p.Value
		default:
			return strings.Join(props, " "), n
		}
	}
}

// key returns the text of a mapping key. A plain key stays plain, and a
// quoted key gets double quotes.
func (f *formatter) key(k ast.Node) string {
	props, k := f.peel(k)
	var text string
	if s, ok := k.(*ast.StringNode); ok && s.Token.Type != token.StringType {
		text = strconv.Quote(s.Value)
	} else {
		text = k.GetToken().Value
	}
	if props != "" {
		text = props + " " + text
	}
	return text
}

// scalar returns the text of a scalar node. A string gets double quotes. The
// other scalars keep the text of the source, so that their type and value do
// not change.
func (f *formatter) scalar(n ast.Node) string {
	switch n := n.(type) {
	case nil:
		return ""
	case *ast.StringNode:
		return strconv.Quote(n.Value)
	case *ast.AliasNode:
		return "*" + n.Value.GetToken().Value
	}
	return n.GetToken().Value
}

// collect appends each comment in the tree of n to acc.
func (f *formatter) collect(n ast.Node, acc *[]*ast.CommentNode) {
	if n == nil || reflect.ValueOf(n).IsNil() {
		return
	}
	add := func(g *ast.CommentGroupNode) {
		if g != nil {
			*acc = append(*acc, g.Comments...)
		}
	}
	add(n.GetComment())
	switch n := n.(type) {
	case *ast.MappingNode:
		for _, e := range n.Values {
			f.collect(e, acc)
		}
		add(n.FootComment)
	case *ast.MappingValueNode:
		f.collect(n.Key, acc)
		f.collect(n.Value, acc)
		add(n.FootComment)
	case *ast.SequenceNode:
		for _, g := range n.ValueHeadComments {
			add(g)
		}
		for _, v := range n.Values {
			f.collect(v, acc)
		}
		add(n.FootComment)
	case *ast.AnchorNode:
		f.collect(n.Value, acc)
	case *ast.TagNode:
		f.collect(n.Value, acc)
	}
}

// inline returns n in flow style, on one line. A mapping has a space after
// "{" and before "}". An empty mapping is "{}".
func (f *formatter) inline(n ast.Node, sc formatScope) string {
	props, n := f.peel(n)
	var text string
	switch n := n.(type) {
	case *ast.MappingNode:
		parts := make([]string, 0, len(n.Values))
		for _, e := range sc.order(n.Values) {
			parts = append(parts, f.key(e.Key)+": "+f.inline(e.Value, sc.child(keyString(e.Key))))
		}
		text = "{}"
		if len(parts) > 0 {
			text = "{ " + strings.Join(parts, ", ") + " }"
		}
	case *ast.SequenceNode:
		parts := make([]string, 0, len(n.Values))
		for _, v := range n.Values {
			parts = append(parts, f.inline(v, sc.item()))
		}
		text = "[" + strings.Join(parts, ", ") + "]"
	case *ast.LiteralNode:
		text = strconv.Quote(n.Value.Value)
	default:
		text = f.scalar(n)
		if text == "" {
			text = "null"
		}
	}
	if props != "" {
		text = props + " " + text
	}
	return text
}

// literal writes the lines of a block scalar with a new indent. It keeps the
// indent of each line relative to the other lines.
func (f *formatter) literal(n *ast.LiteralNode, indent int) {
	origin := n.Value.GetToken().Origin
	// The origin ends with the indent of the line after the scalar.
	if i := strings.LastIndexByte(origin, '\n'); i >= 0 && strings.TrimSpace(origin[i:]) == "" {
		origin = origin[:i]
	}
	cut := math.MaxInt
	for l := range strings.SplitSeq(origin, "\n") {
		if strings.TrimSpace(l) != "" {
			cut = min(cut, len(l)-len(strings.TrimLeft(l, " ")))
		}
	}
	for l := range strings.SplitSeq(origin, "\n") {
		if strings.TrimSpace(l) == "" {
			f.out.WriteString("\n")
			f.blankLast = true
			continue
		}
		f.line(indent, l[cut:])
	}
}

// tag writes one tag of a service on one line. A tag with attributes becomes
// a flow mapping, and a tag that has only a name becomes a string. The
// comments inside a tag that are not on its first line go above the line.
func (f *formatter) tag(item ast.Node, indent, line int) {
	var inner []*ast.CommentNode
	f.collect(item, &inner)
	slices.SortStableFunc(inner, func(a, b *ast.CommentNode) int {
		return cmp.Compare(a.Token.Position.Line, b.Token.Position.Line)
	})
	var above []*ast.CommentNode
	comment := ""
	for _, c := range inner {
		if c.Token.Position.Line == line {
			comment += "  #" + c.Token.Value
			continue
		}
		above = append(above, c)
	}
	f.comments([]commentBlock{{comments: above}}, indent)

	props, n := f.peel(item)
	if m, ok := n.(*ast.MappingNode); ok && len(m.Values) == 1 && keyString(m.Values[0].Key) == "name" {
		if name, ok := m.Values[0].Value.(*ast.StringNode); ok {
			n = name
		}
	}
	text := f.inline(n, formatScope{section: sectionServiceTag, service: true})
	if props != "" {
		text = props + " " + text
	}
	f.line(indent, "- "+text+comment)
}

func (f *formatter) entry(e *ast.MappingValueNode, indent int, sc formatScope, head []commentBlock) {
	f.comments(head, indent)
	line := f.keyLine(e)
	f.node(indent, f.key(e.Key)+":", line, f.trailing(e.Key.GetComment(), line), e.Value, sc.child(keyString(e.Key)), false)
}

// mapping writes the entries of a block mapping. open is the source line of
// the key that owns the mapping. When item is true, the mapping is an item of
// a sequence, and its first entry goes on the line of the dash.
func (f *formatter) mapping(m *ast.MappingNode, indent int, sc formatScope, open int, item bool) {
	entries := sc.order(m.Values)
	headIndent := indent
	if item {
		headIndent = indent - 2
	}
	f.comments(f.blocks(m.GetComment(), open, f.keyLine(entries[0])), headIndent)

	for i, e := range entries {
		blocks := f.blocks(e.GetComment(), 0, f.keyLine(e))
		switch {
		case i == 0 && item:
			f.comments(blocks, headIndent)
			blocks = nil
			f.dash = true
		case i > 0 && f.separated(sc, f.firstLine(e)):
			f.blank()
		}
		f.entry(e, indent, sc, blocks)
		f.foot(e.FootComment, indent)
	}
	f.foot(m.FootComment, indent)
}

// sequence writes the items of a block sequence. open is the source line of
// the key that owns the sequence.
func (f *formatter) sequence(s *ast.SequenceNode, indent int, sc formatScope, open int) {
	isc := sc.item()
	for i, item := range s.Values {
		line := item.GetToken().Position.Line
		var head []commentBlock
		if i == 0 {
			head = f.blocks(s.GetComment(), open, line)
		}
		if i < len(s.ValueHeadComments) {
			head = append(head, f.blocks(s.ValueHeadComments[i], 0, line)...)
		}
		start := line
		if len(head) > 0 {
			start = head[0].comments[0].Token.Position.Line
		}
		if i > 0 && f.separated(sc, start) {
			f.blank()
		}
		f.comments(head, indent)
		if isc.section == sectionServiceTag {
			f.tag(item, indent, line)
			continue
		}
		f.node(indent, "-", line, "", item, isc, true)
	}
	f.foot(s.FootComment, indent)
}

// node writes n after the text that leads its line: a key with its colon, or
// the dash of a sequence item. line is the source line of that text, and
// comment is the trailing comment of that line.
func (f *formatter) node(indent int, text string, line int, comment string, n ast.Node, sc formatScope, item bool) {
	props, n := f.peel(n)
	if props != "" {
		text += " " + props
	}

	switch n := n.(type) {
	case *ast.MappingNode:
		comment += f.trailing(n.GetComment(), line)
		if len(n.Values) == 0 {
			f.line(indent, text+" {}"+comment)
			return
		}
		if item && props == "" && comment == "" {
			f.mapping(n, indent+2, sc, line, true)
			return
		}
		f.line(indent, text+comment)
		f.mapping(n, indent+2, sc, line, false)
	case *ast.SequenceNode:
		comment += f.trailing(n.GetComment(), line)
		if len(n.Values) == 0 {
			f.line(indent, text+" []"+comment)
			return
		}
		f.line(indent, text+comment)
		f.sequence(n, indent+2, sc, line)
	case *ast.LiteralNode:
		comment += f.trailing(n.GetComment(), n.Start.Position.Line)
		f.line(indent, text+" "+n.Start.Value+comment)
		f.literal(n, indent+2)
	default:
		if s := f.scalar(n); s != "" {
			text += " " + s
		}
		if n != nil {
			comment += f.trailing(n.GetComment(), n.GetToken().Position.Line)
		}
		f.line(indent, text+comment)
	}
}

func (f *formatter) root() {
	m := f.doc
	sc := formatScope{section: sectionRoot}
	first, last := m.Values[0], m.Values[len(m.Values)-1]

	// The detached blocks above the first key are the header of the file.
	// The header stays at the top when the first key moves.
	f.comments(f.blocks(m.GetComment(), 0, f.keyLine(first)), 0)
	head := f.blocks(first.GetComment(), 0, f.keyLine(first))
	n := len(head)
	if n > 0 && !head[n-1].detached {
		n--
	}
	f.comments(head[:n], 0)

	for i, e := range sc.order(m.Values) {
		if i > 0 {
			f.blank()
		}
		blocks := f.blocks(e.GetComment(), 0, f.keyLine(e))
		if e == first {
			blocks = head[n:]
		}
		f.entry(e, 0, sc, blocks)
		// The comments after the last key are the end of the file. They stay
		// at the end when the last key moves.
		if e != last {
			f.foot(e.FootComment, 0)
		}
	}
	f.foot(last.FootComment, 0)
	f.foot(m.FootComment, 0)
}

// text returns the text that the formatter wrote, with one line feed at the
// end.
func (f *formatter) text() []byte {
	return []byte(strings.TrimRight(f.out.String(), "\n") + "\n")
}

func (f *formatter) countComments(text []byte) int {
	n := 0
	for _, t := range lexer.Tokenize(string(text)) {
		if t.Type == token.CommentType {
			n++
		}
	}
	return n
}

// misplacedAlias returns the alias of the source that out has above its
// anchor, or nil. The fixed order of keys can move an alias above its anchor,
// and YAML then cannot read the alias.
func (f *formatter) misplacedAlias(out []byte) *ast.AliasNode {
	parsed, err := yamlparser.ParseBytes(out, 0)
	if err != nil || len(parsed.Docs) == 0 {
		return nil
	}
	before := func(a, b *token.Position) bool {
		return a.Line < b.Line || a.Line == b.Line && a.Column < b.Column
	}
	anchors := ast.Filter(ast.AnchorType, parsed.Docs[0].Body)
	for _, n := range ast.Filter(ast.AliasType, parsed.Docs[0].Body) {
		name := n.(*ast.AliasNode).Value.GetToken().Value
		found := slices.ContainsFunc(anchors, func(a ast.Node) bool {
			return a.(*ast.AnchorNode).Name.GetToken().Value == name && before(a.GetToken().Position, n.GetToken().Position)
		})
		if found {
			continue
		}
		for _, src := range ast.Filter(ast.AliasType, f.doc) {
			if alias := src.(*ast.AliasNode); alias.Value.GetToken().Value == name {
				return alias
			}
		}
	}
	return nil
}

// verify compares out with the source. out must decode to the same value and
// keep each comment.
func (f *formatter) verify(out []byte) error {
	src := []byte(strings.Join(f.src, "\n"))
	var before, after any
	if err := yamllib.Unmarshal(src, &before); err != nil {
		return fmt.Errorf("decode the source: %w", err)
	}
	if err := yamllib.Unmarshal(out, &after); err != nil {
		if alias := f.misplacedAlias(out); alias != nil {
			return srcloc.Errorf(newLocation(f.file, alias),
				"the canonical layout puts alias %q above its anchor", alias.Value.GetToken().Value)
		}
		// The message of goccy shows lines of the formatted text, which the
		// user does not have. Keep only the reason.
		if ye, ok := errors.AsType[yamllib.Error](err); ok {
			err = errors.New(ye.GetMessage())
		}
		return fmt.Errorf("the formatted config does not decode: %w", err)
	}
	// The formatter writes a tag that has only a name as a string. Bring the
	// source to the same form before the comparison.
	if root, ok := before.(map[string]any); ok {
		services, _ := root["services"].(map[string]any)
		for svc := range maps.Values(services) {
			def, _ := svc.(map[string]any)
			tags, _ := def["tags"].([]any)
			for i, tag := range tags {
				if m, ok := tag.(map[string]any); ok && len(m) == 1 {
					if name, ok := m["name"].(string); ok {
						tags[i] = name
					}
				}
			}
		}
	}
	if !reflect.DeepEqual(before, after) {
		return errors.New("the formatted config does not decode to the same value")
	}
	if want, got := f.countComments(src), f.countComments(out); want != got {
		return fmt.Errorf("the formatted config has %d comments, the source has %d", got, want)
	}
	return nil
}

// format returns the canonical text of the config.
func (f *formatter) format() ([]byte, error) {
	f.root()
	out := f.text()
	if err := f.verify(out); err != nil {
		if _, ok := errors.AsType[*srcloc.Error](err); ok {
			return nil, err
		}
		return nil, fmt.Errorf("format %s: %w", f.file, err)
	}
	return out, nil
}

package telegram

import (
	"bytes"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/mymmrac/telego"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// formatted is a text and the entities of its formatting, as sendMessage takes them.
type formatted struct {
	Text     string
	Entities []telego.MessageEntity
}

// format reads markdown, CommonMark with GitHub's tables, strikethrough, task lists and bare links, and returns the
// text it shows with the entities of its marks. The entities obey the Bot API's rules of nesting.
func format(markdown string) formatted {
	source := []byte(markdown)
	doc := goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser().Parse(text.NewReader(source))
	w := &writer{source: source}
	w.walk(doc)
	var entities []telego.MessageEntity
	for _, e := range w.entities {
		if e.Length > 0 {
			entities = append(entities, e)
		}
	}
	return formatted{Text: w.text.String(), Entities: entities}
}

// writer writes the text of a Markdown document and the entities over it.
type writer struct {
	source []byte
	text   strings.Builder
	// units is the length of text in UTF-16 code units.
	units int
	// gap is where the last separator between blocks starts; an entity closed right after it ends before it.
	gap, gapEnd int
	// entities are in the order they opened, which is the order of their offsets.
	entities []telego.MessageEntity
	// open is the stack of the marks that are open.
	open []*mark
}

// mark is an open mark: its entity, where its current entity is, and the marks it suspended.
type mark struct {
	entity telego.MessageEntity
	// index is the position of the mark's current entity in entities, -1 while another mark suspends it.
	index     int
	suspended []*mark
}

// walk writes node and everything under it.
func (w *writer) walk(node ast.Node) {
	if w.enter(node) {
		for c := node.FirstChild(); c != nil; c = c.NextSibling() {
			w.walk(c)
		}
	}
	w.exit(node)
}

// write appends s to the text.
func (w *writer) write(s string) {
	w.text.WriteString(s)
	for _, r := range s {
		w.units += utf16.RuneLen(r)
	}
}

// enter writes what comes before the children of n, or n whole, and returns whether its children are to be walked.
func (w *writer) enter(n ast.Node) bool {
	if n.Type() == ast.TypeBlock && n.PreviousSibling() != nil {
		w.gap = w.units
		w.write(separator(n))
		w.gapEnd = w.units
	}
	if e, ok := markOf(n); ok {
		w.begin(e)
		return true
	}
	if s, ok := w.leaf(n); ok {
		w.write(s)
		return false
	}
	return w.block(n)
}

// exit writes what comes after the children of n.
func (w *writer) exit(n ast.Node) {
	if _, ok := markOf(n); ok {
		w.end()
		return
	}
	if destination, ok := linkDestination(n); ok {
		w.write(" (" + destination + ")")
	}
}

// separator is what stands between a block and the block before it: a line break inside a list, an empty line
// elsewhere.
func separator(n ast.Node) string {
	switch n.Parent().(type) {
	case *ast.List, *ast.ListItem:
		return "\n"
	default:
		return "\n\n"
	}
}

// markOf returns the entity of a node that is a mark over its children.
func markOf(n ast.Node) (telego.MessageEntity, bool) {
	switch n := n.(type) {
	case *ast.Emphasis:
		if n.Level == 1 {
			return telego.MessageEntity{Type: telego.EntityTypeItalic}, true
		}
		return telego.MessageEntity{Type: telego.EntityTypeBold}, true
	case *ast.Heading:
		return telego.MessageEntity{Type: telego.EntityTypeBold}, true
	case *east.Strikethrough:
		return telego.MessageEntity{Type: telego.EntityTypeStrikethrough}, true
	case *ast.Blockquote:
		return telego.MessageEntity{Type: telego.EntityTypeBlockquote}, true
	}
	if destination, ok := linkTarget(n); ok && web(destination) {
		return telego.MessageEntity{Type: telego.EntityTypeTextLink, URL: destination}, true
	}
	return telego.MessageEntity{}, false
}

// leaf returns the text of an inline node that is written whole.
func (w *writer) leaf(n ast.Node) (string, bool) {
	switch n := n.(type) {
	case *ast.Text:
		return w.plain(n), true
	case *ast.String:
		return string(n.Value), true
	case *ast.RawHTML:
		return string(n.Segments.Value(w.source)), true
	case *east.TaskCheckBox:
		if n.IsChecked {
			return "☑ ", true
		}
		return "☐ ", true
	}
	return "", false
}

// block writes a node whose text is not the text of its children, and returns whether its children are to be walked.
func (w *writer) block(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.CodeSpan:
		w.code(telego.EntityTypeCode, "", w.span(n))
	case *ast.FencedCodeBlock:
		w.code(telego.EntityTypePre, string(n.Language(w.source)), w.lines(n))
	case *ast.CodeBlock:
		w.code(telego.EntityTypePre, "", w.lines(n))
	case *ast.HTMLBlock:
		closure := ""
		if n.HasClosure() {
			closure = string(n.ClosureLine.Value(w.source))
		}
		w.write(strings.TrimSuffix(w.lines(n)+closure, "\n"))
	case *ast.AutoLink:
		w.autoLink(n)
	case *ast.ThematicBreak:
		w.write("———")
	case *east.Table:
		w.code(telego.EntityTypePre, "", w.table(n))
	case *ast.ListItem:
		w.write(bullet(n))
		return true
	default:
		return true
	}
	return false
}

// plain returns the text of a text node: escapes removed, references resolved, and a line break after it when the
// line breaks there.
func (w *writer) plain(n *ast.Text) string {
	value := n.Segment.Value(w.source)
	if !n.IsRaw() {
		value = util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations(value)))
	}
	if n.SoftLineBreak() || n.HardLineBreak() {
		return string(value) + "\n"
	}
	return string(value)
}

// span returns the content of a code span as written, a line end in it as a space.
func (w *writer) span(n *ast.CodeSpan) string {
	var b strings.Builder
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if t, ok := c.(*ast.Text); ok {
			b.Write(bytes.ReplaceAll(t.Segment.Value(w.source), []byte("\n"), []byte(" ")))
		}
	}
	return b.String()
}

// lines returns the lines of a block as written, without the line end of the last one.
func (w *writer) lines(n ast.Node) string {
	var b strings.Builder
	for i := range n.Lines().Len() {
		line := n.Lines().At(i)
		b.Write(line.Value(w.source))
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// code writes s as one entity of kind, code or pre, which no other entity may contain.
func (w *writer) code(kind, language, s string) {
	w.begin(telego.MessageEntity{Type: kind, Language: language})
	w.write(s)
	w.end()
}

// autoLink writes the address of an autolink, linked when it is a web address.
func (w *writer) autoLink(n *ast.AutoLink) {
	address := string(n.URL(w.source))
	if !web(address) {
		w.write(string(n.Label(w.source)))
		return
	}
	w.begin(telego.MessageEntity{Type: telego.EntityTypeTextLink, URL: address})
	w.write(string(n.Label(w.source)))
	w.end()
}

// bullet returns the start of the line of a list item: its indent, then a bullet or its number.
func bullet(item *ast.ListItem) string {
	list, ok := item.Parent().(*ast.List)
	if !ok {
		return ""
	}
	depth := 0
	for p := ast.Node(list); p != nil; p = p.Parent() {
		if _, ok := p.(*ast.List); ok {
			depth++
		}
	}
	indent := strings.Repeat("   ", depth-1)
	if !list.IsOrdered() {
		return indent + "• "
	}
	index := 0
	for s := item.PreviousSibling(); s != nil; s = s.PreviousSibling() {
		index++
	}
	return indent + strconv.Itoa(list.Start+index) + ". "
}

// table returns the rows of a table as lines of aligned columns: the cells' text, marks removed, padded to the width
// of their column and joined by " | ", and under the header row a line of "-" joined by "-+-".
func (w *writer) table(n *east.Table) string {
	var rows [][]string
	var widths []int
	for row := n.FirstChild(); row != nil; row = row.NextSibling() {
		var cells []string
		for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
			inner := &writer{source: w.source}
			for c := cell.FirstChild(); c != nil; c = c.NextSibling() {
				inner.walk(c)
			}
			if len(widths) <= len(cells) {
				widths = append(widths, 0)
			}
			widths[len(cells)] = max(widths[len(cells)], utf8.RuneCountInString(inner.text.String()))
			cells = append(cells, inner.text.String())
		}
		rows = append(rows, cells)
	}
	var lines []string
	for i, cells := range rows {
		padded := make([]string, len(cells))
		for j, cell := range cells {
			padded[j] = cell + strings.Repeat(" ", widths[j]-utf8.RuneCountInString(cell))
		}
		lines = append(lines, strings.TrimRight(strings.Join(padded, " | "), " "))
		if i == 0 {
			rules := make([]string, len(widths))
			for j, width := range widths {
				rules[j] = strings.Repeat("-", width)
			}
			lines = append(lines, strings.Join(rules, "-+-"))
		}
	}
	return strings.Join(lines, "\n")
}

// linkTarget returns the destination of a link or an image.
func linkTarget(n ast.Node) (string, bool) {
	switch n := n.(type) {
	case *ast.Link:
		return string(n.Destination), true
	case *ast.Image:
		return string(n.Destination), true
	}
	return "", false
}

// linkDestination returns the destination of a link or an image that is not a web address, which is written after its
// text.
func linkDestination(n ast.Node) (string, bool) {
	destination, ok := linkTarget(n)
	return destination, ok && !web(destination)
}

// web reports whether address is an absolute http or https address, which a text_link can open.
func web(address string) bool {
	u, err := url.Parse(address)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// begin opens the mark of e at the end of the text. A code or pre entity suspends every open mark, and a text_link or
// blockquote entity every open text_link and blockquote, until it ends: the Bot API lets no entity contain code, and
// no link or quotation contain another.
func (w *writer) begin(e telego.MessageEntity) {
	opened := &mark{entity: e}
	for _, m := range w.open {
		if m.index >= 0 && conflicts(m.entity.Type, e.Type) {
			w.close(m)
			opened.suspended = append(opened.suspended, m)
		}
	}
	w.start(opened)
	w.open = append(w.open, opened)
}

// end closes the innermost open mark and resumes the marks it suspended.
func (w *writer) end() {
	m := w.open[len(w.open)-1]
	w.open = w.open[:len(w.open)-1]
	w.close(m)
	for _, s := range m.suspended {
		w.start(s)
	}
}

// start begins a new entity of m at the end of the text.
func (w *writer) start(m *mark) {
	e := m.entity
	e.Offset = w.units
	m.index = len(w.entities)
	w.entities = append(w.entities, e)
}

// close ends the entity of m at the end of the text and suspends m.
func (w *writer) close(m *mark) {
	e := &w.entities[m.index]
	end := w.units
	if end == w.gapEnd {
		end = w.gap
	}
	e.Length = max(end-e.Offset, 0)
	m.index = -1
}

// conflicts reports whether an open entity of kind outer must not contain an entity of kind inner.
func conflicts(outer, inner string) bool {
	exclusive := func(kind string) bool {
		return kind == telego.EntityTypeTextLink || kind == telego.EntityTypeBlockquote
	}
	return inner == telego.EntityTypeCode || inner == telego.EntityTypePre || exclusive(outer) && exclusive(inner)
}

// split cuts m into parts whose texts have at most limit UTF-16 code units. A cut falls after the last line break
// inside the limit; when there is none, at the limit, one unit earlier when it would fall inside a surrogate pair. An
// entity a cut falls in becomes one entity over its piece in each part.
func split(m formatted, limit int) []formatted {
	units := utf16.Encode([]rune(m.Text))
	var parts []formatted
	start := 0
	for len(units)-start > limit {
		cut := start + limit
		for cut > start && units[cut-1] != '\n' {
			cut--
		}
		if cut == start {
			cut = start + limit
			if highSurrogate(units[cut-1]) {
				cut--
			}
		}
		parts = append(parts, part(m.Entities, units, start, cut))
		start = cut
	}
	return append(parts, part(m.Entities, units, start, len(units)))
}

// part returns the text of units from start to end and the pieces of entities over it, rebased to its start.
func part(entities []telego.MessageEntity, units []uint16, start, end int) formatted {
	p := formatted{Text: string(utf16.Decode(units[start:end]))}
	for _, e := range entities {
		from, to := max(e.Offset, start), min(e.Offset+e.Length, end)
		if from < to {
			e.Offset, e.Length = from-start, to-from
			p.Entities = append(p.Entities, e)
		}
	}
	return p
}

// highSurrogate reports whether unit is the first unit of a surrogate pair.
func highSurrogate(unit uint16) bool {
	return unit >= 0xd800 && unit < 0xdc00
}

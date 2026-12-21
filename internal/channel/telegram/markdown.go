package telegram

import (
	"bytes"
	"net/url"
	"slices"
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

// block is a block of a text: a paragraph, a pre-formatted block or a quotation, named by the type of its rich block,
// with the runs of its text and the language of a pre-formatted block.
type block struct {
	kind     string
	language string
	runs     []run
}

// run is a piece of text under its marks, outer first. A mark is one opening of it: runs next to each other share a
// mark when one opening covers them.
type run struct {
	text  string
	marks []*mark
}

// mark is a mark named by the type of its rich text, or a quotation while it is open, with the address of a link.
type mark struct {
	kind string
	url  string
}

// format reads markdown, CommonMark with GitHub's tables, strikethrough, task lists and bare links, and returns the
// blocks of the text it shows.
func format(markdown string) []block {
	source := []byte(markdown)
	doc := goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser().Parse(text.NewReader(source))
	w := &writer{source: source}
	w.walk(doc)
	return w.blocks
}

// writer writes the blocks of a Markdown document.
type writer struct {
	source []byte
	blocks []block
	// open are the marks that are open, outer first.
	open []*mark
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

// write appends s under the open marks that no mark opened after them suspends: to a quotation when one of them is a
// quotation, to a paragraph otherwise.
func (w *writer) write(s string) {
	kind, marks := telego.BlockTypeParagraph, []*mark(nil)
	for i, m := range w.open {
		switch {
		case slices.ContainsFunc(w.open[i+1:], func(inner *mark) bool { return suspends(m.kind, inner.kind) }):
		case m.kind == telego.BlockTypeBlockQuotation:
			kind = m.kind
		default:
			marks = append(marks, m)
		}
	}
	if len(w.blocks) == 0 || w.blocks[len(w.blocks)-1].kind != kind {
		w.blocks = append(w.blocks, block{kind: kind})
	}
	b := &w.blocks[len(w.blocks)-1]
	if n := len(b.runs); n > 0 && slices.Equal(b.runs[n-1].marks, marks) {
		b.runs[n-1].text += s
		return
	}
	b.runs = append(b.runs, run{text: s, marks: marks})
}

// enter writes what comes before the children of n, or n whole, and returns whether its children are to be walked.
func (w *writer) enter(n ast.Node) bool {
	if n.Type() == ast.TypeBlock && n.PreviousSibling() != nil {
		w.write(separator(n))
	}
	if m, ok := markOf(n); ok {
		w.begin(m)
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

// markOf returns the mark of a node that is a mark over its children.
func markOf(n ast.Node) (*mark, bool) {
	switch n := n.(type) {
	case *ast.Emphasis:
		if n.Level == 1 {
			return &mark{kind: telego.TextTypeItalic}, true
		}
		return &mark{kind: telego.TextTypeBold}, true
	case *ast.Heading:
		return &mark{kind: telego.TextTypeBold}, true
	case *east.Strikethrough:
		return &mark{kind: telego.TextTypeStrikethrough}, true
	case *ast.Blockquote:
		return &mark{kind: telego.BlockTypeBlockQuotation}, true
	}
	if destination, ok := linkTarget(n); ok && web(destination) {
		return &mark{kind: telego.TextTypeURL, url: destination}, true
	}
	return nil, false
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
		w.marked(&mark{kind: telego.TextTypeCode}, w.span(n))
	case *ast.FencedCodeBlock:
		w.pre(string(n.Language(w.source)), w.lines(n))
	case *ast.CodeBlock:
		w.pre("", w.lines(n))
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
		w.pre("", w.table(n))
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

// marked writes s under m.
func (w *writer) marked(m *mark, s string) {
	w.begin(m)
	w.write(s)
	w.end()
}

// pre writes s as a pre-formatted block of language, which nothing else may be part of; an empty s is no block.
func (w *writer) pre(language, s string) {
	if s == "" {
		return
	}
	w.blocks = append(w.blocks, block{kind: telego.BlockTypePreformatted, language: language, runs: []run{{text: s}}})
}

// autoLink writes the address of an autolink, linked when it is a web address.
func (w *writer) autoLink(n *ast.AutoLink) {
	address := string(n.URL(w.source))
	if !web(address) {
		w.write(string(n.Label(w.source)))
		return
	}
	w.marked(&mark{kind: telego.TextTypeURL, url: address}, string(n.Label(w.source)))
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
			widths[len(cells)] = max(widths[len(cells)], utf8.RuneCountInString(textOf(inner.blocks)))
			cells = append(cells, textOf(inner.blocks))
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

// begin opens m at the end of the text. A quotation starts a block of its own.
func (w *writer) begin(m *mark) {
	w.open = append(w.open, m)
	w.cut(m)
}

// end closes the innermost open mark. A quotation ends the block it is in.
func (w *writer) end() {
	m := w.open[len(w.open)-1]
	w.open = w.open[:len(w.open)-1]
	w.cut(m)
}

// cut starts a new block at the start and at the end of a quotation, so that a quotation inside a quotation is a
// quotation of its own and the outer one opens again after it.
func (w *writer) cut(m *mark) {
	if m.kind == telego.BlockTypeBlockQuotation {
		w.blocks = append(w.blocks, block{kind: m.kind})
	}
}

// suspends reports whether an open mark of kind inner suspends an open mark of kind outer until it closes: the Bot
// API lets no mark contain code, and no link or quotation contain another.
func suspends(outer, inner string) bool {
	exclusive := func(kind string) bool {
		return kind == telego.TextTypeURL || kind == telego.BlockTypeBlockQuotation
	}
	return inner == telego.TextTypeCode || exclusive(outer) && exclusive(inner)
}

// textOf returns the text of blocks.
func textOf(blocks []block) string {
	var b strings.Builder
	for _, bl := range blocks {
		for _, r := range bl.runs {
			b.WriteString(r.text)
		}
	}
	return b.String()
}

// split cuts blocks into parts whose texts have at most richLimit UTF-16 code units. A cut falls after the last line
// break inside the limit; when there is none, at the limit, one unit earlier when it would fall inside a surrogate pair. A
// block or a run a cut falls in continues in the next part as a block of the same kind and a run of the same marks.
func split(blocks []block) [][]block {
	units := utf16.Encode([]rune(textOf(blocks)))
	var parts [][]block
	start := 0
	for len(units)-start > richLimit {
		cut := start + richLimit
		for cut > start && units[cut-1] != '\n' {
			cut--
		}
		if cut == start {
			cut = start + richLimit
			if highSurrogate(units[cut-1]) {
				cut--
			}
		}
		parts = append(parts, part(blocks, start, cut))
		start = cut
	}
	return append(parts, part(blocks, start, len(units)))
}

// part returns the pieces of blocks from the UTF-16 code unit from of their text to the unit to.
func part(blocks []block, from, to int) []block {
	var parts []block
	at := 0
	for _, b := range blocks {
		piece := block{kind: b.kind, language: b.language}
		for _, r := range b.runs {
			units := utf16.Encode([]rune(r.text))
			if start, end := max(from-at, 0), min(to-at, len(units)); start < end {
				piece.runs = append(piece.runs, run{text: string(utf16.Decode(units[start:end])), marks: r.marks})
			}
			at += len(units)
		}
		if piece.runs != nil {
			parts = append(parts, piece)
		}
	}
	return parts
}

// highSurrogate reports whether unit is the first unit of a surrogate pair.
func highSurrogate(unit uint16) bool {
	return unit >= 0xd800 && unit < 0xdc00
}

// rich returns the blocks of a rich message that show blocks. A paragraph or a quotation loses the line breaks at its
// ends and is left out when nothing remains; a quotation holds one paragraph.
func rich(blocks []block) []telego.InputRichBlock {
	var out []telego.InputRichBlock
	for _, b := range blocks {
		if b.kind == telego.BlockTypePreformatted {
			out = append(out, &telego.InputRichBlockPreformatted{Type: b.kind, Text: plain(b.runs[0].text), Language: b.language})
			continue
		}
		runs := trim(b.runs)
		if len(runs) == 0 {
			continue
		}
		var r telego.InputRichBlock = &telego.InputRichBlockParagraph{Type: telego.BlockTypeParagraph, Text: richText(runs, 0)}
		if b.kind == telego.BlockTypeBlockQuotation {
			r = &telego.InputRichBlockBlockQuotation{Type: b.kind, Blocks: []telego.InputRichBlock{r}}
		}
		out = append(out, r)
	}
	return out
}

// trim returns runs without the line breaks at their ends.
func trim(runs []run) []run {
	for len(runs) > 0 && strings.TrimLeft(runs[0].text, "\n") == "" {
		runs = runs[1:]
	}
	for len(runs) > 0 && strings.TrimRight(runs[len(runs)-1].text, "\n") == "" {
		runs = runs[:len(runs)-1]
	}
	if len(runs) == 0 {
		return nil
	}
	runs = slices.Clone(runs)
	runs[0].text = strings.TrimLeft(runs[0].text, "\n")
	runs[len(runs)-1].text = strings.TrimRight(runs[len(runs)-1].text, "\n")
	return runs
}

// richText returns the rich text of runs that share their marks before depth: each run without a mark at depth as
// plain text, and each mark at depth over the runs next to each other it covers.
func richText(runs []run, depth int) telego.RichText {
	var list telego.RichTextList
	for i := 0; i < len(runs); {
		j := i + 1
		if len(runs[i].marks) == depth {
			list = append(list, plain(runs[i].text))
		} else {
			m := runs[i].marks[depth]
			for j < len(runs) && len(runs[j].marks) > depth && runs[j].marks[depth] == m {
				j++
			}
			list = append(list, wrap(m, richText(runs[i:j], depth+1)))
		}
		i = j
	}
	if len(list) == 1 {
		return list[0]
	}
	return &list
}

// wrap returns the rich text of m over t.
func wrap(m *mark, t telego.RichText) telego.RichText {
	switch m.kind {
	case telego.TextTypeBold:
		return &telego.RichTextBold{Type: m.kind, Text: t}
	case telego.TextTypeItalic:
		return &telego.RichTextItalic{Type: m.kind, Text: t}
	case telego.TextTypeStrikethrough:
		return &telego.RichTextStrikethrough{Type: m.kind, Text: t}
	case telego.TextTypeCode:
		return &telego.RichTextCode{Type: m.kind, Text: t}
	}
	return &telego.RichTextURL{Type: m.kind, Text: t, URL: m.url}
}

// plain returns s as plain rich text.
func plain(s string) *telego.RichTextPlain {
	text := telego.RichTextPlain(s)
	return &text
}

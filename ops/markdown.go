package ops

import (
	"strings"
	"unicode/utf8"
)

// The block structure of a CommonMark 0.31.2 document (https://spec.commonmark.org/0.31.2/, sections 4 and 5, with
// link reference definitions of section 4.7): the parsing strategy of the spec's appendix, line by line, in the
// order of the reference implementation commonmark.js (lib/blocks.js). Inline content is not parsed: it does not
// change where blocks start. Tabs count to the next multiple of four columns (section 2.2).

type mdKind uint8

const (
	mdDocument mdKind = iota
	mdQuote
	mdList
	mdItem
	mdHeading
	mdBreak
	mdCode
	mdHTML
	mdParagraph
)

type mdLine struct {
	start int
	text  string
}

type mdBlock struct {
	kind     mdKind
	start    int
	parent   *mdBlock
	children []*mdBlock
	open     bool

	// Lists and list items (section 5.2): the bullet character, or the delimiter of an ordered list.
	marker       byte
	ordered      bool
	markerOffset int
	padding      int

	fenced      bool
	fenceChar   byte
	fenceLength int
	fenceOffset int

	htmlType int

	level   int
	heading string

	// Paragraph lines, without their leading white space (CommonMark 0.31.2 section 4.8); link reference
	// definitions are removed when the paragraph closes or becomes a setext heading (section 4.7).
	lines []mdLine
}

type mdParser struct {
	line      string
	lineStart int

	offset, column     int
	nextNonspace       int
	nextNonspaceColumn int
	indent             int
	indented, blank    bool
	partialTab         bool

	doc, tip, oldtip, lastMatched *mdBlock
	allClosed                     bool
}

func parseMarkdown(src string) *mdBlock {
	p := &mdParser{}
	p.doc = &mdBlock{kind: mdDocument, open: true}
	p.tip = p.doc
	for i := 0; i < len(src); {
		j := i
		for j < len(src) && src[j] != '\n' && src[j] != '\r' {
			j++
		}
		p.incorporate(i, src[i:j])
		if j+1 < len(src) && src[j] == '\r' && src[j+1] == '\n' {
			j++
		}
		i = j + 1
	}
	for p.tip != nil {
		p.finalize(p.tip)
	}
	prune(p.doc)
	return p.doc
}

func (p *mdParser) at(i int) int {
	if i < len(p.line) {
		return int(p.line[i])
	}
	return -1
}

func isSpaceOrTab(c int) bool {
	return c == ' ' || c == '\t'
}

func (p *mdParser) findNextNonspace() {
	i, cols := p.offset, p.column
	for i < len(p.line) {
		switch p.line[i] {
		case ' ':
			cols++
		case '\t':
			cols += 4 - cols%4
		default:
			goto done
		}
		i++
	}
done:
	p.blank = i == len(p.line)
	p.nextNonspace, p.nextNonspaceColumn = i, cols
	p.indent = cols - p.column
	p.indented = p.indent >= 4
}

func (p *mdParser) advanceNextNonspace() {
	p.offset, p.column = p.nextNonspace, p.nextNonspaceColumn
	p.partialTab = false
}

// advanceOffset moves count characters, or count columns when columns is set (a tab may then be consumed in part;
// CommonMark 0.31.2 section 2.2).
func (p *mdParser) advanceOffset(count int, columns bool) {
	for count > 0 && p.offset < len(p.line) {
		if p.line[p.offset] != '\t' {
			p.partialTab = false
			p.offset++
			p.column++
			count--
			continue
		}
		toTab := 4 - p.column%4
		if !columns {
			p.partialTab = false
			p.column += toTab
			p.offset++
			count--
			continue
		}
		p.partialTab = toTab > count
		step := min(toTab, count)
		p.column += step
		if !p.partialTab {
			p.offset++
		}
		count -= step
	}
}

func (p *mdParser) incorporate(lineStart int, line string) {
	p.line, p.lineStart = line, lineStart
	p.oldtip = p.tip
	p.offset, p.column, p.blank, p.partialTab = 0, 0, false, false
	container := p.doc
	for len(container.children) > 0 {
		last := container.children[len(container.children)-1]
		if !last.open {
			break
		}
		container = last
		p.findNextNonspace()
		r := p.continues(container)
		if r == 2 {
			return
		}
		if r == 1 {
			container = container.parent
			break
		}
	}
	p.allClosed = container == p.oldtip
	p.lastMatched = container
	leaf := container.kind == mdCode || container.kind == mdHTML
	for !leaf {
		p.findNextNonspace()
		if !p.indented && !maybeSpecial(p.at(p.nextNonspace)) {
			p.advanceNextNonspace()
			break
		}
		r := p.blockStart(container)
		if r == 0 {
			p.advanceNextNonspace()
			break
		}
		container = p.tip
		leaf = r == 2
	}
	if !p.allClosed && !p.blank && p.tip.kind == mdParagraph {
		// A lazy continuation line (section 5.1).
		p.addLine()
		return
	}
	p.closeUnmatched()
	if k := container.kind; k == mdParagraph || k == mdCode || k == mdHTML {
		p.addLine()
		if k == mdHTML && container.htmlType <= 5 && htmlCloses(container.htmlType, p.line[p.offset:]) {
			p.finalize(container)
		}
	} else if p.offset < len(p.line) && !p.blank {
		p.addChild(mdParagraph, p.offset)
		p.advanceNextNonspace()
		p.addLine()
	}
}

func maybeSpecial(c int) bool {
	switch c {
	case '#', '`', '~', '*', '+', '_', '=', '<', '>', '-':
		return true
	}
	return c >= '0' && c <= '9'
}

func (p *mdParser) addLine() {
	if p.tip.kind == mdParagraph {
		if len(p.tip.lines) == 0 {
			// The first line, or the first after link reference definitions taken off at a setext underline
			// (CommonMark 0.31.2 section 4.3).
			p.tip.start = p.lineStart + p.offset
		}
		p.tip.lines = append(p.tip.lines, mdLine{start: p.lineStart + p.offset, text: p.line[p.offset:]})
	}
}

func canContain(parent, child mdKind) bool {
	if parent == mdList {
		return child == mdItem
	}
	return (parent == mdDocument || parent == mdQuote || parent == mdItem) && child != mdItem
}

func (p *mdParser) addChild(kind mdKind, offset int) *mdBlock {
	for !canContain(p.tip.kind, kind) {
		p.finalize(p.tip)
	}
	b := &mdBlock{kind: kind, start: p.lineStart + offset, parent: p.tip, open: true}
	p.tip.children = append(p.tip.children, b)
	p.tip = b
	return b
}

func (p *mdParser) closeUnmatched() {
	if p.allClosed {
		return
	}
	for p.oldtip != p.lastMatched {
		parent := p.oldtip.parent
		p.finalize(p.oldtip)
		p.oldtip = parent
	}
	p.allClosed = true
}

func (p *mdParser) finalize(b *mdBlock) {
	b.open = false
	p.tip = b.parent
	if b.kind == mdParagraph {
		removeDefinitions(b)
	}
}

// prune takes out the paragraphs of link reference definitions only, which are no blocks (section 4.7). They are
// taken out after parsing, as commonmark.js does: while parsing they are content, so a list item that starts with
// one does not start with a blank line.
func prune(b *mdBlock) {
	kept := b.children[:0]
	for _, c := range b.children {
		if c.kind == mdParagraph && len(c.lines) == 0 {
			continue
		}
		prune(c)
		kept = append(kept, c)
	}
	b.children = kept
}

// continues says whether an open block continues on the current line: 0 it does (its markers consumed), 1 it does
// not, 2 the line closed it and is consumed (commonmark.js 0.31.2, lib/blocks.js, continue).
func (p *mdParser) continues(b *mdBlock) int {
	switch b.kind {
	case mdDocument, mdList:
	case mdQuote:
		if p.indented || p.at(p.nextNonspace) != '>' {
			return 1
		}
		p.advanceNextNonspace()
		p.advanceOffset(1, false)
		if isSpaceOrTab(p.at(p.offset)) {
			p.advanceOffset(1, true)
		}
	case mdItem:
		switch {
		case p.blank && len(b.children) == 0:
			// A list item can begin with at most one blank line (section 5.2).
			return 1
		case p.blank:
			p.advanceNextNonspace()
		case p.indent >= b.markerOffset+b.padding:
			p.advanceOffset(b.markerOffset+b.padding, true)
		default:
			return 1
		}
	case mdHeading, mdBreak:
		return 1
	case mdCode:
		return p.codeContinues(b)
	case mdHTML:
		if p.blank && (b.htmlType == 6 || b.htmlType == 7) {
			return 1
		}
	case mdParagraph:
		if p.blank {
			return 1
		}
	}
	return 0
}

func (p *mdParser) codeContinues(b *mdBlock) int {
	if !b.fenced {
		switch {
		case p.indent >= 4:
			p.advanceOffset(4, true)
		case p.blank:
			p.advanceNextNonspace()
		default:
			return 1
		}
		return 0
	}
	if p.indent <= 3 && p.at(p.nextNonspace) == int(b.fenceChar) {
		n := run(p.line, p.nextNonspace, b.fenceChar)
		if n >= b.fenceLength && onlySpaceOrTab(p.line[p.nextNonspace+n:]) {
			p.finalize(b)
			return 2
		}
	}
	for i := b.fenceOffset; i > 0 && isSpaceOrTab(p.at(p.offset)); i-- {
		p.advanceOffset(1, true)
	}
	return 0
}

func run(s string, i int, c byte) int {
	n := 0
	for i+n < len(s) && s[i+n] == c {
		n++
	}
	return n
}

func onlySpaceOrTab(s string) bool {
	for i := range len(s) {
		if s[i] != ' ' && s[i] != '\t' {
			return false
		}
	}
	return true
}

// blockStart opens the blocks that start at the current position (commonmark.js 0.31.2, lib/blocks.js,
// blockStarts, in its order): 0 none, 1 a container (look for more), 2 a leaf.
func (p *mdParser) blockStart(container *mdBlock) int {
	nn := p.nextNonspace
	rest := p.line[nn:]
	c := p.at(nn)
	if !p.indented {
		switch c {
		case '>':
			p.advanceNextNonspace()
			p.advanceOffset(1, false)
			if isSpaceOrTab(p.at(p.offset)) {
				p.advanceOffset(1, true)
			}
			p.closeUnmatched()
			p.addChild(mdQuote, nn)
			return 1
		case '#':
			if n := run(rest, 0, '#'); n <= 6 && (n == len(rest) || isSpaceOrTab(int(rest[n]))) {
				p.advanceNextNonspace()
				p.advanceOffset(n, false)
				for isSpaceOrTab(p.at(p.offset)) {
					p.advanceOffset(1, false)
				}
				p.closeUnmatched()
				h := p.addChild(mdHeading, nn)
				h.level = n
				h.heading = strings.TrimSpace(atxContent(p.line[p.offset:]))
				p.advanceOffset(len(p.line)-p.offset, false)
				return 2
			}
		case '`', '~':
			n := run(rest, 0, rest[0])
			if n >= 3 && (c == '~' || !strings.Contains(rest[n:], "`")) {
				p.closeUnmatched()
				b := p.addChild(mdCode, nn)
				b.fenced, b.fenceChar, b.fenceLength, b.fenceOffset = true, rest[0], n, p.indent
				p.advanceNextNonspace()
				p.advanceOffset(n, false)
				return 2
			}
		case '<':
			for t := 1; t <= 7; t++ {
				if !htmlOpens(t, rest) {
					continue
				}
				// Type 7 cannot interrupt a paragraph, nor follow a lazy one (section 4.6).
				if t == 7 && (container.kind == mdParagraph || !p.allClosed && !p.blank && p.tip.kind == mdParagraph) {
					break
				}
				p.closeUnmatched()
				p.addChild(mdHTML, p.offset).htmlType = t
				return 2
			}
		}
		if container.kind == mdParagraph && (c == '=' || c == '-') && setextLine(rest) {
			p.closeUnmatched()
			removeDefinitions(container)
			if len(container.lines) > 0 {
				h := &mdBlock{kind: mdHeading, start: container.start, parent: container.parent, open: true}
				h.level = 1
				if c == '-' {
					h.level = 2
				}
				h.heading = joinLines(container.lines)
				siblings := container.parent.children
				siblings[len(siblings)-1] = h
				p.tip = h
				p.advanceOffset(len(p.line)-p.offset, false)
				return 2
			}
		}
		if thematicBreak(rest) {
			p.closeUnmatched()
			p.addChild(mdBreak, nn)
			p.advanceOffset(len(p.line)-p.offset, false)
			return 2
		}
	}
	if !p.indented || container.kind == mdList {
		if item, ok := p.listMarker(container); ok {
			p.closeUnmatched()
			if t := p.tip; t.kind != mdList || t.ordered != item.ordered || t.marker != item.marker {
				l := p.addChild(mdList, nn)
				l.ordered, l.marker = item.ordered, item.marker
			}
			b := p.addChild(mdItem, nn)
			b.ordered, b.marker, b.markerOffset, b.padding = item.ordered, item.marker, item.markerOffset, item.padding
			return 1
		}
	}
	if p.indented && p.tip.kind != mdParagraph && !p.blank {
		p.advanceOffset(4, true)
		p.closeUnmatched()
		p.addChild(mdCode, p.offset)
		return 2
	}
	return 0
}

// atxContent is an ATX heading's content without its optional closing sequence (section 4.2).
func atxContent(s string) string {
	t := strings.TrimRight(s, " \t")
	j := len(t)
	for j > 0 && t[j-1] == '#' {
		j--
	}
	switch {
	case j == len(t):
		return s
	case strings.TrimLeft(t[:j], " \t") == "":
		return ""
	case t[j-1] == ' ' || t[j-1] == '\t':
		return t[:j]
	}
	return s
}

func setextLine(s string) bool {
	n := run(s, 0, s[0])
	return onlySpaceOrTab(s[n:])
}

func thematicBreak(s string) bool {
	c := s[0]
	if c != '*' && c != '_' && c != '-' {
		return false
	}
	n := 0
	for i := range len(s) {
		switch s[i] {
		case c:
			n++
		case ' ', '\t':
		default:
			return false
		}
	}
	return n >= 3
}

type listItem struct {
	marker       byte
	ordered      bool
	markerOffset int
	padding      int
}

// listMarker reads a list marker at the next non-space position and consumes it with the spaces that belong to it
// (section 5.2).
func (p *mdParser) listMarker(container *mdBlock) (listItem, bool) {
	if p.indent >= 4 {
		return listItem{}, false
	}
	nn := p.nextNonspace
	rest := p.line[nn:]
	var item listItem
	n := 0
	switch c := p.at(nn); {
	case c == '*' || c == '+' || c == '-':
		item.marker, n = rest[0], 1
	case c >= '0' && c <= '9':
		value := 0
		for n < len(rest) && n < 10 && rest[n] >= '0' && rest[n] <= '9' {
			value = value*10 + int(rest[n]-'0')
			n++
		}
		if n > 9 || n == len(rest) || (rest[n] != '.' && rest[n] != ')') {
			return listItem{}, false
		}
		// An ordered list interrupts a paragraph only when it starts at 1 (CommonMark 0.31.2 section 5.2).
		if container.kind == mdParagraph && value != 1 {
			return listItem{}, false
		}
		item.ordered, item.marker = true, rest[n]
		n++
	default:
		return listItem{}, false
	}
	if n < len(rest) && !isSpaceOrTab(int(rest[n])) {
		return listItem{}, false
	}
	// An empty list item cannot interrupt a paragraph (CommonMark 0.31.2 section 5.2).
	if container.kind == mdParagraph && strings.TrimLeft(rest[n:], " \t\f\v") == "" {
		return listItem{}, false
	}
	item.markerOffset = p.indent
	p.advanceNextNonspace()
	p.advanceOffset(n, true)
	startColumn, startOffset := p.column, p.offset
	for {
		p.advanceOffset(1, true)
		if p.column-startColumn >= 5 || !isSpaceOrTab(p.at(p.offset)) {
			break
		}
	}
	spaces := p.column - startColumn
	if spaces >= 5 || spaces < 1 || p.at(p.offset) == -1 {
		item.padding = n + 1
		p.column, p.offset = startColumn, startOffset
		if isSpaceOrTab(p.at(p.offset)) {
			p.advanceOffset(1, true)
		}
	} else {
		item.padding = n + spaces
	}
	return item, true
}

// joinLines is a setext heading's text: its lines without the white space at their ends, joined by a space
// (contract/openapi.yaml chunkText).
func joinLines(lines []mdLine) string {
	var b strings.Builder
	for i, l := range lines {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(strings.TrimSpace(l.text))
	}
	return strings.TrimSpace(b.String())
}

// removeDefinitions takes the link reference definitions off the start of a paragraph (section 4.7) and says
// whether there were any. Like a paragraph of definitions only, which is no block, they go with the block before.
func removeDefinitions(b *mdBlock) bool {
	if len(b.lines) == 0 || !strings.HasPrefix(b.lines[0].text, "[") {
		return false
	}
	var s strings.Builder
	for _, l := range b.lines {
		s.WriteString(l.text)
		s.WriteByte('\n')
	}
	content := s.String()
	consumed := 0
	for consumed < len(content) && content[consumed] == '[' {
		n := definition(content[consumed:])
		if n == 0 {
			break
		}
		consumed += n
	}
	if consumed == 0 {
		return false
	}
	b.lines = b.lines[strings.Count(content[:consumed], "\n"):]
	if len(b.lines) > 0 {
		// The definitions belong to no block (CommonMark 0.31.2 section 4.7): the paragraph starts after them.
		b.start = b.lines[0].start
	}
	return true
}

// definition gives the length of the link reference definition at the start of s, through its line ending, or 0
// (CommonMark 0.31.2 section 4.7).
func definition(s string) int {
	label := linkLabel(s)
	if label == 0 || label >= len(s) || s[label] != ':' {
		return 0
	}
	if strings.TrimSpace(s[1:label-1]) == "" {
		return 0
	}
	pos, ok := linkDestination(s, spaceAndNewline(s, label+1))
	if !ok {
		return 0
	}
	beforeTitle := pos
	if t := spaceAndNewline(s, pos); t != pos {
		if end, ok := linkTitle(s, t); ok {
			if n, ok := lineEnd(s, end); ok {
				return n
			}
		}
	}
	if n, ok := lineEnd(s, beforeTitle); ok {
		return n
	}
	return 0
}

// linkLabel gives the length of the link label at the start of s, brackets included, or 0 (section 4.7: at most
// 999 characters, no unescaped brackets inside).
func linkLabel(s string) int {
	chars := 0
	for i := 1; i < len(s); {
		c := s[i]
		switch {
		case c == ']':
			return i + 1
		case c == '[':
			return 0
		case c == '\\' && i+1 < len(s):
			i++
			chars++
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
		chars++
		if chars > 999 {
			return 0
		}
	}
	return 0
}

// spaceAndNewline skips spaces and tabs with at most one line ending among them (CommonMark 0.31.2 section 4.7).
func spaceAndNewline(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	if i < len(s) && s[i] == '\n' {
		i++
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
	}
	return i
}

func lineEnd(s string, i int) (int, bool) {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	if i == len(s) {
		return i, true
	}
	if s[i] == '\n' {
		return i + 1, true
	}
	return 0, false
}

func isASCIIPunct(c byte) bool {
	return c >= '!' && c <= '/' || c >= ':' && c <= '@' || c >= '[' && c <= '`' || c >= '{' && c <= '~'
}

// linkDestination reads a link destination (section 6.3): in pointy brackets, or a nonempty run without spaces
// or ASCII controls whose unescaped parentheses balance.
func linkDestination(s string, i int) (int, bool) {
	if i < len(s) && s[i] == '<' {
		for j := i + 1; j < len(s); j++ {
			switch s[j] {
			case '>':
				return j + 1, true
			case '<', '\n':
				return 0, false
			case '\\':
				if j+1 < len(s) && isASCIIPunct(s[j+1]) {
					j++
				}
			}
		}
		return 0, false
	}
	start, open := i, 0
	for i < len(s) {
		c := s[i]
		if c == '\\' && i+1 < len(s) && isASCIIPunct(s[i+1]) {
			i += 2
			continue
		}
		if c == '(' {
			open++
		} else if c == ')' {
			if open == 0 {
				break
			}
			open--
		} else if c <= ' ' || c == 0x7f {
			break
		}
		i++
	}
	return i, i > start && open == 0
}

// linkTitle reads a link title (section 6.3) in double quotes, single quotes or parentheses.
func linkTitle(s string, i int) (int, bool) {
	if i >= len(s) {
		return 0, false
	}
	closer := s[i]
	switch closer {
	case '"', '\'':
	case '(':
		closer = ')'
	default:
		return 0, false
	}
	for j := i + 1; j < len(s); j++ {
		switch c := s[j]; {
		case c == '\\' && j+1 < len(s) && isASCIIPunct(s[j+1]):
			j++
		case c == closer:
			return j + 1, true
		case closer == ')' && c == '(':
			return 0, false
		}
	}
	return 0, false
}

var htmlType1 = [...]string{"script", "pre", "textarea", "style"}

var htmlType6 = [...]string{
	"address", "article", "aside", "base", "basefont", "blockquote", "body", "caption", "center", "col", "colgroup",
	"dd", "details", "dialog", "dir", "div", "dl", "dt", "fieldset", "figcaption", "figure", "footer", "form", "frame",
	"frameset", "h1", "h2", "h3", "h4", "h5", "h6", "head", "header", "hr", "html", "iframe", "legend", "li", "link",
	"main", "menu", "menuitem", "nav", "noframes", "ol", "optgroup", "option", "p", "param", "search", "section",
	"summary", "table", "tbody", "td", "tfoot", "th", "thead", "title", "tr", "track", "ul",
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

// htmlOpens says whether s, starting with <, starts an HTML block of type t (section 4.6).
func htmlOpens(t int, s string) bool {
	switch t {
	case 1:
		for _, name := range htmlType1 {
			if hasPrefixFold(s[1:], name) {
				r := s[1+len(name):]
				return r == "" || r[0] == ' ' || r[0] == '\t' || r[0] == '>'
			}
		}
	case 2:
		return strings.HasPrefix(s, "<!--")
	case 3:
		return strings.HasPrefix(s, "<?")
	case 4:
		return len(s) > 2 && s[1] == '!' && (s[2]|0x20 >= 'a' && s[2]|0x20 <= 'z')
	case 5:
		return strings.HasPrefix(s, "<![CDATA[")
	case 6:
		r := strings.TrimPrefix(s[1:], "/")
		for _, name := range htmlType6 {
			if hasPrefixFold(r, name) {
				a := r[len(name):]
				if a == "" || a[0] == ' ' || a[0] == '\t' || a[0] == '>' || strings.HasPrefix(a, "/>") {
					return true
				}
			}
		}
	case 7:
		n := htmlTag(s)
		return n > 0 && onlySpaceOrTab(s[n:])
	}
	return false
}

func htmlCloses(t int, s string) bool {
	switch t {
	case 1:
		for _, name := range htmlType1 {
			for i := strings.Index(s, "</"); i >= 0; {
				if hasPrefixFold(s[i+2:], name+">") {
					return true
				}
				j := strings.Index(s[i+2:], "</")
				if j < 0 {
					break
				}
				i += 2 + j
			}
		}
	case 2:
		return strings.Contains(s, "-->")
	case 3:
		return strings.Contains(s, "?>")
	case 4:
		return strings.Contains(s, ">")
	case 5:
		return strings.Contains(s, "]]>")
	}
	return false
}

func isLetter(c byte) bool {
	return c|0x20 >= 'a' && c|0x20 <= 'z'
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func skipSpaceTab(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

// htmlTag gives the length of the complete open or closing tag at the start of s (section 6.6), or 0; type 7
// excludes open tags with the tag names of type 1.
func htmlTag(s string) int {
	i := 1
	closing := i < len(s) && s[i] == '/'
	if closing {
		i++
	}
	nameStart := i
	if i >= len(s) || !isLetter(s[i]) {
		return 0
	}
	for i < len(s) && (isLetter(s[i]) || isDigit(s[i]) || s[i] == '-') {
		i++
	}
	if closing {
		i = skipSpaceTab(s, i)
		if i < len(s) && s[i] == '>' {
			return i + 1
		}
		return 0
	}
	for _, name := range htmlType1 {
		if strings.EqualFold(s[nameStart:i], name) {
			return 0
		}
	}
	for {
		j := skipSpaceTab(s, i)
		if j < len(s) && s[j] == '>' {
			return j + 1
		}
		if j+1 < len(s) && s[j] == '/' && s[j+1] == '>' {
			return j + 2
		}
		if j == i || j >= len(s) {
			return 0
		}
		// An attribute: a name, then optionally = and a value (CommonMark 0.31.2 section 6.6).
		c := s[j]
		if !isLetter(c) && c != '_' && c != ':' {
			return 0
		}
		j++
		for j < len(s) && (isLetter(s[j]) || isDigit(s[j]) || strings.IndexByte("_.:-", s[j]) >= 0) {
			j++
		}
		i = j
		k := skipSpaceTab(s, j)
		if k < len(s) && s[k] == '=' {
			k = skipSpaceTab(s, k+1)
			if k >= len(s) {
				return 0
			}
			switch q := s[k]; q {
			case '"', '\'':
				end := strings.IndexByte(s[k+1:], q)
				if end < 0 {
					return 0
				}
				i = k + 1 + end + 1
			default:
				e := k
				for e < len(s) && strings.IndexByte(" \t\n\"'=<>`", s[e]) < 0 {
					e++
				}
				if e == k {
					return 0
				}
				i = e
			}
		}
	}
}

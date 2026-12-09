package ops

import (
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// Options are the sizes of contract/openapi.yaml: MaxSize and Overlap in code points.
type Options struct {
	MaxSize, Overlap int
}

type Box struct {
	X0, Y0, X1, Y1 float64
}

type Span struct {
	Element string
	Start   int
	End     int
	Page    int
	Box     *Box
}

type Chunk struct {
	Text     string
	Size     int
	Overlap  int
	Headings []string
	Spans    []Span
}

// Problems of contract/openapi.yaml ChunkResult.problem.
const (
	ProblemTooDeep         = "too_deep"
	ProblemOverlapTooLarge = "overlap_too_large"
)

// ChunkText chunks a plain text, or a CommonMark document when markdown is set. (contract/openapi.yaml)
func ChunkText(s string, markdown bool, o Options) ([]Chunk, string) {
	if o.Overlap >= o.MaxSize {
		return nil, ProblemOverlapTooLarge
	}
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "�")
	}
	root := &node{start: 0, end: len(s), level: -1}
	if markdown {
		root = markdownTree(s)
	}
	e := &engine{text: s, runes: newRuneIndex(s)}
	raw := e.chunks(root, o.MaxSize, o.Overlap)
	out := make([]Chunk, len(raw))
	for i, r := range raw {
		start, end := e.runes.at(r.start), e.runes.at(r.end)
		out[i] = Chunk{
			Text:     s[r.start:r.end],
			Size:     end - start,
			Overlap:  e.runes.at(r.core) - start,
			Headings: r.headings,
			Spans:    []Span{{Start: start, End: end}},
		}
	}
	return out, ""
}

// markdownTree parses s as CommonMark 0.31.2 (goldmark v1.8.7, block parsers only, no extensions) into sections of the document's
// headings, top-level blocks and the blocks of block quotes and lists. Each node runs from where its block starts
// to where the next one starts, so the children of a node cover it with nothing left over.
func markdownTree(s string) *node {
	src := []byte(s)
	doc := blockParser().Parse(text.NewReader(src))
	root := &node{start: 0, end: len(s), level: -1}
	root.children = sections(blockNodes(doc, src, 0, len(s), true))
	return root
}

func blockStart(b ast.Node) int {
	if p := b.Pos(); p >= 0 {
		return p
	}
	if l := b.Lines(); l != nil && l.Len() > 0 {
		return l.At(0).Start
	}
	if c := b.FirstChild(); c != nil {
		return blockStart(c)
	}
	return -1
}

func blockNodes(parent ast.Node, src []byte, start, end int, top bool) []*node {
	var out []*node
	var containers []ast.Node
	for c := parent.FirstChild(); c != nil; c = c.NextSibling() {
		p := blockStart(c)
		if p < 0 || p < start || p > end {
			continue
		}
		if len(out) > 0 && p < out[len(out)-1].start {
			continue
		}
		n := &node{start: p, level: -1}
		if h, ok := c.(*ast.Heading); ok && top {
			n.level = h.Level
			n.heading = headingText(h, src)
		}
		out = append(out, n)
		n.end = end
		if len(out) > 1 {
			out[len(out)-2].end = p
		}
		switch c.Kind() {
		case ast.KindList, ast.KindListItem, ast.KindBlockquote:
			containers = append(containers, c)
		default:
			containers = append(containers, nil)
		}
	}
	if len(out) > 0 {
		out[0].start = start
	}
	for i, c := range containers {
		if c != nil {
			out[i].children = blockNodes(c, src, out[i].start, out[i].end, false)
		}
	}
	return out
}

func headingText(h *ast.Heading, src []byte) string {
	var b strings.Builder
	lines := h.Lines()
	for i := range lines.Len() {
		if i > 0 {
			b.WriteByte(' ')
		}
		seg := lines.At(i)
		b.Write(seg.Value(src))
	}
	return strings.TrimSpace(b.String())
}

func sections(items []*node) []*node {
	var out []*node
	for i := 0; i < len(items); {
		h := items[i]
		if h.level < 0 {
			out = append(out, h)
			i++
			continue
		}
		j := i + 1
		for j < len(items) && (items[j].level < 0 || items[j].level > h.level) {
			j++
		}
		h.isHeading = true
		sec := &node{start: h.start, end: items[j-1].end, level: -1, heading: h.heading, section: true}
		sec.children = append([]*node{h}, sections(items[i+1:j])...)
		out = append(out, sec)
		i = j
	}
	return out
}

// blockParser parses the block structure only (CommonMark 0.31.2 sections 4 and 5, with link reference definitions):
// inline content does not change where blocks start, and goldmark v1.8.7's renderer is not linked.
func blockParser() parser.Parser {
	return parser.NewParser(parser.WithBlockParsers(parser.DefaultBlockParsers()...),
		parser.WithParagraphTransformers(parser.DefaultParagraphTransformers()...))
}

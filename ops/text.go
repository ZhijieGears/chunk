package ops

import (
	"strings"
	"unicode/utf8"

	"github.com/ZhijieGears/gearkit/go/docstruct"
)

// Options are the sizes of contract/openapi.yaml: MaxSize and Overlap in code points.
type Options struct {
	MaxSize, Overlap int
}

type Chunk struct {
	Text     string
	Size     int
	Overlap  int
	Headings []string
	Spans    []docstruct.Span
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
			Spans:    []docstruct.Span{{Start: start, End: end}},
		}
	}
	return out, ""
}

// markdownTree parses s as CommonMark 0.31.2 (parseMarkdown) into sections of the document's headings, top-level
// blocks and the blocks of block quotes and lists. Each node runs from where its block starts to where the next one
// starts, so the children of a node cover it with nothing left over.
func markdownTree(s string) *node {
	root := &node{start: 0, end: len(s), level: -1}
	root.children = sections(blockNodes(parseMarkdown(s), 0, len(s), true))
	return root
}

func blockNodes(parent *mdBlock, start, end int, top bool) []*node {
	out := make([]*node, len(parent.children))
	for i, c := range parent.children {
		n := &node{start: c.start, end: end, level: -1}
		if i == 0 {
			n.start = start
		}
		if i+1 < len(parent.children) {
			n.end = parent.children[i+1].start
		}
		if top && c.kind == mdHeading {
			n.level, n.heading = c.level, c.heading
		}
		if c.kind == mdList || c.kind == mdItem || c.kind == mdQuote {
			n.children = blockNodes(c, n.start, n.end, false)
		}
		out[i] = n
	}
	return out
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

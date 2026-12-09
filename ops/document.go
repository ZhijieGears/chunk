package ops

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Element is an element of a structured document (contract/openapi.yaml Element). Level, Page and Box are zero or
// nil when not given.
type Element struct {
	Type     string
	ID       string
	Text     string
	Level    int
	HasLevel bool
	Page     int
	Box      *Box
	Children []Element
}

// maxDepth is the deepest nesting of elements chunked (contract/openapi.yaml ChunkResult.problem too_deep).
const maxDepth = 64

type leaf struct {
	start, end int
	element    string
	page       int
	box        *Box
}

type docBuilder struct {
	b      strings.Builder
	leaves []leaf
	skip   []string
}

// separator joins the children of an element of type parent (contract/openapi.yaml chunkDocument).
func separator(parent string) string {
	switch parent {
	case "table":
		return "\n"
	case "row":
		return " | "
	case "cell":
		return "\n"
	}
	return "\n\n"
}

func (d *docBuilder) list(elems []Element, parent, pointer string, page int, box *Box, depth int) ([]*node, bool) {
	if depth > maxDepth {
		return nil, false
	}
	var out []*node
	for i, el := range elems {
		if slices.Contains(d.skip, el.Type) {
			continue
		}
		if len(el.Children) == 0 && el.Text == "" && el.Type != "cell" {
			continue
		}
		mark := d.b.Len()
		if len(out) > 0 {
			d.b.WriteString(separator(parent))
		}
		n, ok := d.element(el, pointer+"/"+strconv.Itoa(i), page, box, depth)
		if !ok {
			return nil, false
		}
		if n == nil {
			d.truncate(mark)
			continue
		}
		out = append(out, n)
	}
	if !isContainer(parent) {
		out = sections(out)
	}
	return out, true
}

func isContainer(t string) bool {
	return t == "table" || t == "row" || t == "cell"
}

func (d *docBuilder) truncate(n int) {
	s := d.b.String()[:n]
	d.b.Reset()
	d.b.WriteString(s)
}

func (d *docBuilder) element(el Element, pointer string, page int, box *Box, depth int) (*node, bool) {
	if el.Page > 0 {
		page = el.Page
	}
	if el.Box != nil {
		box = el.Box
	}
	ref := el.ID
	if ref == "" {
		ref = pointer
	}
	n := &node{start: d.b.Len(), level: -1}
	if len(el.Children) > 0 {
		kids, ok := d.list(el.Children, el.Type, pointer+"/children", page, box, depth+1)
		if !ok {
			return nil, false
		}
		if len(kids) == 0 && el.Type != "cell" {
			return nil, true
		}
		n.children = kids
	} else {
		text := el.Text
		if !utf8.ValidString(text) {
			text = strings.ToValidUTF8(text, "�")
		}
		d.b.WriteString(text)
		d.leaves = append(d.leaves, leaf{start: n.start, end: d.b.Len(), element: ref, page: page, box: box})
		switch el.Type {
		case "title":
			n.level = 0
			n.heading = strings.TrimSpace(text)
		case "heading":
			n.level = 1
			if el.HasLevel {
				n.level = el.Level
			}
			n.heading = strings.TrimSpace(text)
		}
	}
	n.end = d.b.Len()
	return n, true
}

// ChunkDocument chunks a structured document, leaving out the elements whose type is in skip. (contract/openapi.yaml)
func ChunkDocument(elems []Element, skip []string, o Options) ([]Chunk, string) {
	if o.Overlap >= o.MaxSize {
		return nil, ProblemOverlapTooLarge
	}
	d := &docBuilder{skip: skip}
	kids, ok := d.list(elems, "", "/elements", 0, nil, 1)
	if !ok {
		return nil, ProblemTooDeep
	}
	s := d.b.String()
	root := &node{start: 0, end: len(s), level: -1, children: kids}
	e := &engine{text: s, runes: newRuneIndex(s)}
	raw := e.chunks(root, o.MaxSize, o.Overlap)
	out := make([]Chunk, len(raw))
	for i, r := range raw {
		start := e.runes.at(r.start)
		out[i] = Chunk{
			Text:     s[r.start:r.end],
			Size:     e.runes.at(r.end) - start,
			Overlap:  e.runes.at(r.core) - start,
			Headings: r.headings,
			Spans:    d.spans(e.runes, r.start, r.end),
		}
	}
	return out, ""
}

func (d *docBuilder) spans(x runeIndex, a, b int) []Span {
	out := []Span{}
	i := sort.Search(len(d.leaves), func(i int) bool { return d.leaves[i].end > a })
	for ; i < len(d.leaves) && d.leaves[i].start < b; i++ {
		l := d.leaves[i]
		s, e := max(a, l.start), min(b, l.end)
		if s >= e {
			continue
		}
		base := x.at(l.start)
		out = append(out, Span{Element: l.element, Start: x.at(s) - base, End: x.at(e) - base, Page: l.page, Box: l.box})
	}
	return out
}

package ops

import (
	"slices"
)

type node struct {
	start, end int
	children   []*node
	level      int
	heading    string
	section    bool
	isHeading  bool
}

type core struct {
	start, end int
	headings   []string
}

type piece struct {
	start, end int
	node       *node
	from       int
}

type engine struct {
	text   string
	runes  runeIndex
	budget int
	cores  []core
}

func (e *engine) size(a, b int) int {
	a, b = trim(e.text, a, b)
	return e.runes.at(b) - e.runes.at(a)
}

func (e *engine) fits(a, b int) bool {
	return e.size(a, b) <= e.budget
}

func (e *engine) emit(a, b int, headings []string) {
	a, b = trim(e.text, a, b)
	if a < b {
		e.cores = append(e.cores, core{start: a, end: b, headings: headings})
	}
}

func withHeading(path []string, p piece) []string {
	for n := p.node; n != nil; n = n.children[0] {
		if n.section {
			path = append(slices.Clip(path), n.heading)
		}
		if len(n.children) != 1 {
			break
		}
	}
	return path
}

func (e *engine) cut(p piece, path []string) {
	if e.fits(p.start, p.end) {
		e.emit(p.start, p.end, withHeading(path, p))
		return
	}
	kids := e.split(p)
	if len(kids) == 0 {
		// A single grapheme cluster larger than the budget is never cut. (contract/openapi.yaml)
		e.emit(p.start, p.end, withHeading(path, p))
		return
	}
	inner := path
	if p.node != nil && p.node.section {
		inner = append(slices.Clip(path), p.node.heading)
	}
	if len(kids) == 1 {
		e.cut(kids[0], inner)
		return
	}
	var group []piece
	flush := func() {
		switch {
		case len(group) == 0:
		case len(group) == 1 && group[0].node != nil && group[0].node.isHeading:
			// A section's heading alone: it is in the headings of the chunks that follow. (contract/openapi.yaml)
		case len(group) == 1:
			e.emit(group[0].start, group[0].end, withHeading(inner, group[0]))
		default:
			e.emit(group[0].start, group[len(group)-1].end, inner)
		}
		group = group[:0]
	}
	for _, k := range kids {
		if !e.fits(k.start, k.end) {
			flush()
			e.cut(k, inner)
			continue
		}
		if len(group) > 0 && !e.fits(group[0].start, k.end) {
			flush()
		}
		group = append(group, k)
	}
	flush()
}

func (e *engine) split(p piece) []piece {
	if p.node != nil && len(p.node.children) > 0 {
		out := make([]piece, len(p.node.children))
		for i, c := range p.node.children {
			out[i] = piece{start: c.start, end: c.end, node: c}
		}
		return out
	}
	s := e.text[p.start:p.end]
	for level := p.from; level < levels; level++ {
		cs := cuts(level, s)
		if len(cs) == 0 {
			continue
		}
		out := make([]piece, 0, len(cs)+1)
		prev := 0
		for _, c := range append(cs, len(s)) {
			out = append(out, piece{start: p.start + prev, end: p.start + c, from: level + 1})
			prev = c
		}
		return out
	}
	return nil
}

// overlapStart gives where chunk i starts with its overlap: the earliest sentence start, or else word start, in the
// chunk before it from which there are at most overlap code points up to where chunk i's core starts. (contract/openapi.yaml)
func (e *engine) overlapStart(prev, cur core, overlap int) int {
	if overlap == 0 || !slices.Equal(prev.headings, cur.headings) {
		return cur.start
	}
	end := e.runes.at(cur.start)
	s := e.text[prev.start:prev.end]
	for _, level := range []int{levelSentence, levelWord} {
		starts := append([]int{0}, cuts(level, s)...)
		for _, c := range starts {
			a, _ := trim(e.text, prev.start+c, cur.start)
			if a < cur.start && end-e.runes.at(a) <= overlap {
				return a
			}
		}
	}
	return cur.start
}

type rawChunk struct {
	start, core, end int
	headings         []string
}

func (e *engine) chunks(root *node, maxSize, overlap int) []rawChunk {
	e.budget = maxSize - overlap
	e.cut(piece{start: root.start, end: root.end, node: root}, nil)
	out := make([]rawChunk, len(e.cores))
	for i, c := range e.cores {
		start := c.start
		if i > 0 {
			start = e.overlapStart(e.cores[i-1], c, overlap)
		}
		headings := c.headings
		if headings == nil {
			headings = []string{}
		}
		out[i] = rawChunk{start: start, core: c.start, end: c.end, headings: headings}
	}
	return out
}

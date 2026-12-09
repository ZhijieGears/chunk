package main

// The reference chunker: contract/openapi.yaml written out a second time, plainly, on code points (a []rune text and
// code point positions everywhere), without the implementation's byte offsets, rune index or early exits. It
// shares only the segmenters with the implementation, clipperhouse/uax29 v2.7.0 (Unicode 17.0.0); Markdown's block
// structure comes from another parser, goldmark v1.8.7, where the implementation has its own.

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/clipperhouse/uax29/v2/sentences"
	"github.com/clipperhouse/uax29/v2/words"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	gmtext "github.com/yuin/goldmark/text"
)

type rnode struct {
	a, b     int
	kids     []*rnode
	lvl      int
	head     string
	section  bool
	headOnly bool
}

type rcore struct {
	a, b  int
	heads []string
}

type ref struct {
	r      []rune
	budget int
	cores  []rcore
}

func isBreak(r []rune, i int) int {
	switch r[i] {
	case '\r':
		if i+1 < len(r) && r[i+1] == '\n' {
			return 2
		}
		return 1
	case '\n', '\v', '\f', 0x85, 0x2028, 0x2029:
		return 1
	}
	return 0
}

func (f *ref) trimmed(a, b int) (int, int) {
	for a < b && unicode.IsSpace(f.r[a]) {
		a++
	}
	for b > a && unicode.IsSpace(f.r[b-1]) {
		b--
	}
	return a, b
}

func (f *ref) fits(a, b int) bool {
	a, b = f.trimmed(a, b)
	return b-a <= f.budget
}

func (f *ref) byteCuts(a, b int, starts []int) []int {
	s := string(f.r[a:b])
	var out []int
	for _, st := range starts {
		if st > 0 && st < len(s) {
			out = append(out, a+utf8.RuneCountInString(s[:st]))
		}
	}
	return out
}

func (f *ref) levelCuts(level, a, b int) []int {
	s := string(f.r[a:b])
	var starts []int
	switch level {
	case 0, 1:
		var out []int
		i := a
		for i < b {
			n := isBreak(f.r, i)
			if n == 0 {
				i++
				continue
			}
			if level == 1 {
				i += n
				if i < b {
					out = append(out, i)
				}
				continue
			}
			breaks, para := 0, false
			for i < b {
				if n := isBreak(f.r, i); n > 0 {
					breaks++
					para = para || f.r[i] == 0x2029
					i += n
				} else if unicode.IsSpace(f.r[i]) {
					i++
				} else {
					break
				}
			}
			if (breaks > 1 || para) && i < b {
				out = append(out, i)
			}
		}
		return out
	case 2:
		it := sentences.FromString(s)
		for it.Next() {
			starts = append(starts, it.Start())
		}
	case 3:
		it := words.FromString(s)
		prevOpen := false
		for it.Next() {
			first := []rune(it.Value())[0]
			open := unicode.Is(unicode.Ps, first) || unicode.Is(unicode.Pi, first)
			if strings.TrimFunc(it.Value(), unicode.IsSpace) != "" && !prevOpen && (open || !unicode.IsPunct(first)) {
				starts = append(starts, it.Start())
			}
			prevOpen = open
		}
	default:
		it := graphemes.FromString(s)
		for it.Next() {
			starts = append(starts, it.Start())
		}
	}
	return f.byteCuts(a, b, starts)
}

func (f *ref) add(a, b int, heads []string) {
	a, b = f.trimmed(a, b)
	if a < b {
		f.cores = append(f.cores, rcore{a, b, slices.Clone(heads)})
	}
}

type rpiece struct {
	a, b int
	n    *rnode
	lvl  int
}

func pathOf(heads []string, p rpiece) []string {
	out := slices.Clone(heads)
	n := p.n
	for n != nil {
		if n.section {
			out = append(out, n.head)
		}
		if len(n.kids) == 1 {
			n = n.kids[0]
		} else {
			n = nil
		}
	}
	return out
}

func (f *ref) units(p rpiece) []rpiece {
	if p.n != nil && len(p.n.kids) > 0 {
		var out []rpiece
		for _, k := range p.n.kids {
			out = append(out, rpiece{k.a, k.b, k, 0})
		}
		return out
	}
	for level := p.lvl; level < 5; level++ {
		cs := f.levelCuts(level, p.a, p.b)
		if len(cs) == 0 {
			continue
		}
		var out []rpiece
		edges := append(append([]int{p.a}, cs...), p.b)
		for i := 0; i+1 < len(edges); i++ {
			out = append(out, rpiece{edges[i], edges[i+1], nil, level + 1})
		}
		return out
	}
	return nil
}

func (f *ref) chunk(p rpiece, heads []string) {
	if f.fits(p.a, p.b) {
		f.add(p.a, p.b, pathOf(heads, p))
		return
	}
	own := slices.Clone(heads)
	if p.n != nil && p.n.section {
		own = append(own, p.n.head)
	}
	us := f.units(p)
	switch len(us) {
	case 0:
		f.add(p.a, p.b, own)
		return
	case 1:
		f.chunk(us[0], own)
		return
	}
	var run []rpiece
	close := func() {
		if len(run) == 1 {
			if run[0].n == nil || !run[0].n.headOnly {
				f.add(run[0].a, run[0].b, pathOf(own, run[0]))
			}
		} else if len(run) > 1 {
			f.add(run[0].a, run[len(run)-1].b, own)
		}
		run = nil
	}
	for _, u := range us {
		switch {
		case !f.fits(u.a, u.b):
			close()
			f.chunk(u, own)
		case len(run) > 0 && f.fits(run[0].a, u.b):
			run = append(run, u)
		default:
			close()
			run = []rpiece{u}
		}
	}
	close()
}

type rchunk struct {
	a, own, b int
	heads     []string
}

func (f *ref) run(root *rnode, maxSize, overlap int) []rchunk {
	f.budget = maxSize - overlap
	f.chunk(rpiece{root.a, root.b, root, 0}, []string{})
	var out []rchunk
	for i, c := range f.cores {
		a := c.a
		if i > 0 && overlap > 0 && slices.Equal(f.cores[i-1].heads, c.heads) {
			p := f.cores[i-1]
			for _, level := range []int{2, 3} {
				starts := append([]int{p.a}, f.levelCuts(level, p.a, p.b)...)
				found := false
				for _, st := range starts {
					st, _ = f.trimmed(st, c.a)
					if st < c.a && c.a-st <= overlap {
						a, found = st, true
						break
					}
				}
				if found {
					break
				}
			}
		}
		out = append(out, rchunk{a, c.a, c.b, c.heads})
	}
	return out
}

func refSections(items []*rnode) []*rnode {
	var out []*rnode
	for i := 0; i < len(items); i++ {
		h := items[i]
		if h.lvl < 0 {
			out = append(out, h)
			continue
		}
		j := i + 1
		for j < len(items) && (items[j].lvl < 0 || items[j].lvl > h.lvl) {
			j++
		}
		h.headOnly = true
		out = append(out, &rnode{
			a: h.a, b: items[j-1].b, lvl: -1, head: h.head, section: true,
			kids: append([]*rnode{h}, refSections(items[i+1:j])...),
		})
		i = j - 1
	}
	return out
}

// refText chunks a text (contract chunkText) into the result object of the contract. (contract/openapi.yaml)
func refText(s string, markdown bool, maxSize, overlap int) m {
	if overlap >= maxSize {
		return m{"chunks": []any{}, "problem": "overlap_too_large"}
	}
	f := &ref{r: []rune(s)}
	root := &rnode{a: 0, b: len(f.r), lvl: -1}
	if markdown {
		root.kids = refSections(mdBlocks(blockParser().Parse(gmtext.NewReader([]byte(s))), []byte(s), 0, len(s), true))
		toRunes(root, s)
		root.a, root.b = 0, len(f.r)
	}
	chunks := []any{}
	for _, c := range f.run(root, maxSize, overlap) {
		chunks = append(chunks, m{
			"text": string(f.r[c.a:c.b]), "size": c.b - c.a, "overlap": c.own - c.a,
			"headings": strs(c.heads), "spans": []any{m{"start": c.a, "end": c.b}},
		})
	}
	return m{"chunks": chunks}
}

func strs(s []string) []any {
	out := []any{}
	for _, x := range s {
		out = append(out, x)
	}
	return out
}

func mdBlocks(parent ast.Node, src []byte, a, b int, top bool) []*rnode {
	var out []*rnode
	var inner []ast.Node
	for c := parent.FirstChild(); c != nil; c = c.NextSibling() {
		p := c.Pos()
		if p < 0 && c.Lines() != nil && c.Lines().Len() > 0 {
			p = c.Lines().At(0).Start
		}
		for x := c.FirstChild(); p < 0 && x != nil; x = x.FirstChild() {
			p = x.Pos()
		}
		if p < a || p > b || (len(out) > 0 && p < out[len(out)-1].a) {
			continue
		}
		n := &rnode{a: p, b: b, lvl: -1}
		if h, ok := c.(*ast.Heading); ok && top {
			n.lvl = h.Level
			var parts []string
			for i := 0; i < h.Lines().Len(); i++ {
				seg := h.Lines().At(i)
				parts = append(parts, strings.TrimSpace(string(seg.Value(src))))
			}
			// The lines of a setext heading without the white space at their ends, joined by a space
			// (contract/openapi.yaml chunkText).
			n.head = strings.TrimSpace(strings.Join(parts, " "))
		}
		if len(out) > 0 {
			out[len(out)-1].b = p
		}
		out = append(out, n)
		if c.Kind() == ast.KindList || c.Kind() == ast.KindListItem || c.Kind() == ast.KindBlockquote {
			inner = append(inner, c)
		} else {
			inner = append(inner, nil)
		}
	}
	if len(out) > 0 {
		out[0].a = a
	}
	for i, c := range inner {
		if c != nil {
			out[i].kids = mdBlocks(c, src, out[i].a, out[i].b, false)
		}
	}
	return out
}

func toRunes(n *rnode, s string) {
	n.a, n.b = utf8.RuneCountInString(s[:n.a]), utf8.RuneCountInString(s[:n.b])
	for _, k := range n.kids {
		toRunes(k, s)
	}
}

type rleaf struct {
	a, b    int
	element string
	page    int
	box     any
}

type rdoc struct {
	r      []rune
	leaves []rleaf
	skip   []string
	deep   bool
}

func sepFor(parent string) string {
	switch parent {
	case "table", "cell":
		return "\n"
	case "row":
		return " | "
	}
	return "\n\n"
}

func (d *rdoc) build(elems []any, parent, ptr string, page int, box any, depth int) []*rnode {
	if depth > 64 {
		d.deep = true
		return nil
	}
	var out []*rnode
	for i, x := range elems {
		el, _ := x.(m)
		typ, _ := el["type"].(string)
		text, _ := el["text"].(string)
		kids, _ := el["children"].([]any)
		if slices.Contains(d.skip, typ) || (len(kids) == 0 && text == "" && typ != "cell") {
			continue
		}
		pg, bx := page, box
		if p, ok := el["page"].(int); ok {
			pg = p
		}
		if b, ok := el["box"]; ok {
			bx = b
		}
		id, _ := el["id"].(string)
		if id == "" {
			id = ptr + "/" + strconv.Itoa(i)
		}
		mark := len(d.r)
		if len(out) > 0 {
			d.r = append(d.r, []rune(sepFor(parent))...)
		}
		n := &rnode{a: len(d.r), lvl: -1}
		if len(kids) > 0 {
			n.kids = d.build(kids, typ, ptr+"/"+strconv.Itoa(i)+"/children", pg, bx, depth+1)
			if d.deep {
				return nil
			}
			if len(n.kids) == 0 && typ != "cell" {
				d.r = d.r[:mark]
				continue
			}
		} else {
			d.r = append(d.r, []rune(text)...)
			d.leaves = append(d.leaves, rleaf{n.a, len(d.r), id, pg, bx})
			switch typ {
			case "title":
				n.lvl, n.head = 0, strings.TrimSpace(text)
			case "heading":
				n.lvl, n.head = 1, strings.TrimSpace(text)
				if l, ok := el["level"].(int); ok {
					n.lvl = l
				}
			}
		}
		n.b = len(d.r)
		out = append(out, n)
	}
	if parent != "table" && parent != "row" && parent != "cell" {
		out = refSections(out)
	}
	return out
}

// refDocument chunks a document (contract chunkDocument) into the result object of the contract. (contract/openapi.yaml)
func refDocument(doc m, skip []string, maxSize, overlap int) m {
	if overlap >= maxSize {
		return m{"chunks": []any{}, "problem": "overlap_too_large"}
	}
	d := &rdoc{skip: skip}
	elems, _ := doc["elements"].([]any)
	kids := d.build(elems, "", "/elements", 0, nil, 1)
	if d.deep {
		return m{"chunks": []any{}, "problem": "too_deep"}
	}
	f := &ref{r: d.r}
	chunks := []any{}
	for _, c := range f.run(&rnode{a: 0, b: len(d.r), lvl: -1, kids: kids}, maxSize, overlap) {
		spans := []any{}
		for _, l := range d.leaves {
			a, b := max(c.a, l.a), min(c.b, l.b)
			if a >= b {
				continue
			}
			sp := m{"element": l.element, "start": a - l.a, "end": b - l.a}
			if l.page > 0 {
				sp["page"] = l.page
			}
			if l.box != nil {
				sp["box"] = l.box
			}
			spans = append(spans, sp)
		}
		chunks = append(chunks, m{
			"text": string(d.r[c.a:c.b]), "size": c.b - c.a, "overlap": c.own - c.a,
			"headings": strs(c.heads), "spans": spans,
		})
	}
	return m{"chunks": chunks}
}

// blockParser parses the block structure only (CommonMark 0.31.2 sections 4 and 5, with link reference definitions):
// inline content does not change where blocks start, and goldmark v1.8.7's renderer is not linked.
func blockParser() parser.Parser {
	return parser.NewParser(parser.WithBlockParsers(parser.DefaultBlockParsers()...),
		parser.WithParagraphTransformers(parser.DefaultParagraphTransformers()...))
}

package ops

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
)

// The CommonMark 0.31.2 spec's examples (https://spec.commonmark.org/0.31.2/spec.json) give only HTML, so the block
// structure of each is taken from goldmark v1.8.7, the differential reference (candidates.yaml), after checking
// that goldmark renders that example exactly as the spec does.

type specExample struct {
	Markdown string `json:"markdown"`
	HTML     string `json:"html"`
	Example  int    `json:"example"`
	Section  string `json:"section"`
}

func specExamples(t *testing.T) []specExample {
	t.Helper()
	b, err := os.ReadFile("../tests/sources/commonmark/spec.json")
	if err != nil {
		t.Fatal(err)
	}
	var out []specExample
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// byLine are the examples where goldmark v1.8.7 places a code block that starts inside a tab past the tab's
// expansion, inside the code's text: there the start of each block is compared by its line only.
var byLine = map[int]bool{5: true, 6: true, 7: true}

// tree writes a block tree as text: one line per block, its kind, where it starts (after any white space; with
// lines, its line from 0) and, for headings, the level and text.
func tree(b *strings.Builder, depth int, kind string, start int, src string, level int, heading string, lines bool) {
	for start < len(src) && strings.IndexByte(" \t\r\n", src[start]) >= 0 {
		start++
	}
	if lines {
		start = strings.Count(src[:min(start, len(src))], "\n")
	}
	fmt.Fprintf(b, "%s%s %d", strings.Repeat("  ", depth), kind, start)
	if kind == "heading" {
		fmt.Fprintf(b, " h%d %q", level, heading)
	}
	b.WriteByte('\n')
}

var ownKinds = map[mdKind]string{
	mdQuote: "quote", mdList: "list", mdItem: "item", mdHeading: "heading", mdBreak: "break", mdCode: "code",
	mdHTML: "html", mdParagraph: "paragraph",
}

func ownTree(b *strings.Builder, blk *mdBlock, depth int, src string, lines bool) {
	for _, c := range blk.children {
		tree(b, depth, ownKinds[c.kind], c.start, src, c.level, c.heading, lines)
		ownTree(b, c, depth+1, src, lines)
	}
}

func goldmarkTree(b *strings.Builder, n ast.Node, depth int, src []byte, lines bool) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		var kind string
		switch c.Kind() {
		case ast.KindBlockquote:
			kind = "quote"
		case ast.KindList:
			kind = "list"
		case ast.KindListItem:
			kind = "item"
		case ast.KindHeading:
			kind = "heading"
		case ast.KindThematicBreak:
			kind = "break"
		case ast.KindCodeBlock, ast.KindFencedCodeBlock:
			kind = "code"
		case ast.KindHTMLBlock:
			kind = "html"
		case ast.KindParagraph, ast.KindTextBlock:
			kind = "paragraph"
		default:
			continue
		}
		start := c.Pos()
		if start < 0 && c.Lines() != nil && c.Lines().Len() > 0 {
			start = c.Lines().At(0).Start
		}
		level, heading := 0, ""
		if h, ok := c.(*ast.Heading); ok {
			level = h.Level
			var parts []string
			for i := range h.Lines().Len() {
				seg := h.Lines().At(i)
				parts = append(parts, strings.TrimSpace(string(seg.Value(src))))
			}
			heading = strings.TrimSpace(strings.Join(parts, " "))
		}
		tree(b, depth, kind, start, string(src), level, heading, lines)
		goldmarkTree(b, c, depth+1, src, lines)
	}
}

func TestBlocksOfSpecExamples(t *testing.T) {
	md := goldmark.New(goldmark.WithRendererOptions(html.WithUnsafe(), html.WithXHTML()))
	blocks := parser.NewParser(parser.WithBlockParsers(parser.DefaultBlockParsers()...),
		parser.WithParagraphTransformers(parser.DefaultParagraphTransformers()...))
	for _, ex := range specExamples(t) {
		var rendered bytes.Buffer
		if err := md.Convert([]byte(ex.Markdown), &rendered); err != nil || rendered.String() != ex.HTML {
			t.Errorf("example %d (%s): goldmark renders %q, the spec %q", ex.Example, ex.Section, rendered.String(), ex.HTML)
			continue
		}
		src := []byte(ex.Markdown)
		var want, got strings.Builder
		goldmarkTree(&want, blocks.Parse(text.NewReader(src)), 0, src, byLine[ex.Example])
		ownTree(&got, parseMarkdown(ex.Markdown), 0, ex.Markdown, byLine[ex.Example])
		if got.String() != want.String() {
			t.Errorf("example %d (%s) %q:\n%s\nwant (goldmark):\n%s", ex.Example, ex.Section, ex.Markdown, got.String(), want.String())
		}
	}
}

// positionTree is the block structure as commonmark-js-blocks.json writes it: paragraphs and headings without where
// they start (commonmark.js counts link reference definitions into the paragraph after them), headings without
// their text (commonmark.js gives it only as inline content).
func positionTree(b *strings.Builder, blk *mdBlock, depth int, src string) {
	for _, c := range blk.children {
		start := c.start
		for start < len(src) && strings.IndexByte(" \t\r\n", src[start]) >= 0 {
			start++
		}
		b.WriteString(strings.Repeat("  ", depth) + ownKinds[c.kind])
		switch c.kind {
		case mdParagraph:
		case mdHeading:
			fmt.Fprintf(b, " h%d", c.level)
		default:
			fmt.Fprintf(b, " %d", start)
		}
		b.WriteByte('\n')
		positionTree(b, c, depth+1, src)
	}
}

func TestBlocksAgainstCommonmarkJS(t *testing.T) {
	b, err := os.ReadFile("../tests/sources/commonmark/commonmark-js-blocks.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Entries []struct{ Markdown, Blocks string }
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	for _, e := range f.Entries {
		var got strings.Builder
		positionTree(&got, parseMarkdown(e.Markdown), 0, e.Markdown)
		if got.String() != e.Blocks {
			t.Errorf("%q:\n%s\nwant (commonmark.js):\n%s", e.Markdown, got.String(), e.Blocks)
		}
	}
}

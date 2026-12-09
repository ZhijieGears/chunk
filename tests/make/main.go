// Command make writes tests/cases/*.json: go run ./tests/make <dir> writes cases/<file> under dir (go run
// ./tests/make tests from the repository root to update them).
//
// Every expected result comes from the reference chunker in ref.go, written from contract/openapi.yaml without the
// implementation (launchpad docs/platform/gears.md section 2.4): every case is source reference.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
)

type m = map[string]any

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./tests/make <dir>")
		os.Exit(2)
	}
	root, err := os.OpenRoot(os.Args[1])
	if err == nil {
		err = root.MkdirAll("cases", 0o750)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for name, f := range map[string]m{
		"chunk-text.json":     {"operation": "chunkText", "cases": textCases()},
		"chunk-document.json": {"operation": "chunkDocument", "cases": documentCases()},
	} {
		var b bytes.Buffer
		e := json.NewEncoder(&b)
		e.SetEscapeHTML(false)
		e.SetIndent("", " ")
		if err := e.Encode(f); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := root.WriteFile(path.Join("cases", name), b.Bytes(), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

type textCase struct {
	note     string
	format   string
	maxSize  int
	overlap  int
	text     string
	noParams bool
}

func textCases() []any {
	lorem := "Retrieval cuts long texts into chunks. Each chunk keeps where it came from. A sentence is never split " +
		"when it fits. Short ones are joined."
	md := "# Guide\n\nThis guide explains chunking.\n\n## Install\n\nRun the installer. It takes a minute.\n\n" +
		"```sh\nmake install\nmake check\n```\n\n## Use\n\n- first item of the list\n- second item, a little longer\n" +
		"  - nested item\n\n> A quote with two sentences. The second one is here.\n\n### Details\n\nDetails text.\n"
	var out []any
	for _, c := range []textCase{
		{note: "fits whole", maxSize: 1000, text: lorem},
		{note: "defaults: format text, no overlap", maxSize: 60, text: lorem, noParams: true},
		{note: "sentences joined greedily", maxSize: 60, text: lorem},
		{note: "one sentence per chunk", maxSize: 40, text: lorem},
		{note: "a sentence too long is cut at words", maxSize: 20, text: lorem},
		{
			note: "punctuation stays with its word; opening punctuation with the next", maxSize: 12,
			text: "Words (in brackets), «quoted» and “curly” ones; done!",
		},
		{note: "words too long are cut at grapheme clusters", maxSize: 4, text: "Internationalisation matters."},
		{
			note: "paragraphs are not mixed with parts of a cut paragraph", maxSize: 50,
			text: "Short paragraph.\n\nA much longer paragraph that has to be cut. It has three sentences. This is the third.\n\nTail.",
		},
		{note: "lines before sentences", maxSize: 30, text: "line one is here\nline two is here\nline three is here"},
		{
			note: "CRLF, U+2028 and U+2029 are line breaks; U+2029 ends a paragraph", maxSize: 12,
			text: "alpha beta\r\ngamma delta epsilon zeta eta theta",
		},
		{note: "white space-only lines between breaks make a paragraph break", maxSize: 15, text: "first part\n  \t\nsecond part here"},
		{note: "Chinese sentences end at 。！？", maxSize: 12, text: "今天天气很好。我们去公园散步吧！你觉得怎么样？好的。"},
		{note: "Chinese without punctuation is cut at single ideographs", maxSize: 5, text: "检索增强生成需要把长文切成块"},
		{note: "Japanese mixed scripts", maxSize: 10, text: "東京は日本の首都です。カタカナとひらがなが混ざります。"},
		{note: "Thai has no spaces between words", maxSize: 8, text: "ภาษาไทยไม่มีการเว้นวรรคระหว่างคำ"},
		{note: "Hindi danda ends a sentence", maxSize: 20, text: "यह पहला वाक्य है। यह दूसरा वाक्य है।"},
		{note: "Arabic question mark", maxSize: 16, text: "كيف حالك؟ أنا بخير. شكرا لك."},
		{note: "a ZWJ emoji sequence is one grapheme cluster", maxSize: 3, text: "ab👩‍👩‍👧c"},
		{note: "a grapheme cluster larger than max_size is a chunk of its own", maxSize: 1, text: "éx👨‍👩‍👧‍👦"},
		{note: "positions count code points beyond the BMP", maxSize: 6, text: "𝐀𝐁𝐂 𝐃𝐄𝐅 𝐆𝐇𝐈"},
		{note: "overlap repeats whole sentences", maxSize: 80, overlap: 40, text: lorem},
		{note: "overlap falls back to words when the last sentence is longer", maxSize: 30, overlap: 10, text: lorem},
		{note: "overlap in Chinese", maxSize: 16, overlap: 6, text: "今天天气很好。我们去公园散步吧！你觉得怎么样？好的。"},
		{note: "overlap not below max_size", maxSize: 10, overlap: 10, text: lorem},
		{note: "empty text", maxSize: 10, text: ""},
		{note: "white space only", maxSize: 10, text: " \n\t \n "},
		{note: "leading and trailing white space are not in chunks", maxSize: 100, text: "\n\n  Hello there.  \n"},
		{note: "markdown fits whole", format: "markdown", maxSize: 1000, text: md},
		{note: "markdown sections and blocks", format: "markdown", maxSize: 60, text: md},
		{note: "markdown small chunks", format: "markdown", maxSize: 25, text: md},
		{note: "markdown with overlap stays within sections", format: "markdown", maxSize: 60, overlap: 20, text: md},
		{
			note: "markdown setext headings", format: "markdown", maxSize: 30,
			text: "Top\n===\n\nIntro paragraph text.\n\nSub\n---\n\nSub text that is longer than this.\n",
		},
		{
			note: "markdown heading inside a list item is not a section", format: "markdown", maxSize: 20,
			text: "- # inside\n  more text here\n- other item\n",
		},
		{
			note: "markdown table is a paragraph cut at its rows", format: "markdown", maxSize: 30,
			text: "| a | b |\n|---|---|\n| 1 | 2 |\n| 3 | 4 |\n| 5 | 6 |\n",
		},
		{
			note: "markdown text before the first heading", format: "markdown", maxSize: 30,
			text: "Preface text here.\n\n# One\n\nBody of one.\n\n# Two\n\nBody of two is longer.\n",
		},
		{
			note: "markdown a lone heading of a section that does not fit is left out", format: "markdown", maxSize: 20,
			text: "# Heading\n\nA paragraph longer than twenty characters.\n",
		},
		{
			note: "markdown deeper levels close at a higher heading", format: "markdown", maxSize: 20,
			text: "# A\n\n## A1\n\ntext a1\n\n# B\n\ntext b\n",
		},
		{
			// CommonMark 0.31.2 examples 71, 81, 216 and 565, a blank line apart: closing ATX sequences, a setext
			// heading of two lines, definitions before a setext underline, a paragraph of definitions only.
			note: "markdown spec examples: headings and link reference definitions", format: "markdown", maxSize: 16,
			text: "## foo ##\n  ###   bar    ###\n\nFoo *bar\nbaz*\n====\n\n[foo]: /url\n===\n[foo]\n\n[foo][bar]\n\n[foo]: /url1\n[bar]: /url2\n",
		},
		{
			// CommonMark 0.31.2 examples 150, 232, 278 and 304, a blank line apart: an HTML block to a blank line,
			// a lazy continuation line, list items starting with a blank line, an ordered list that cannot
			// interrupt a paragraph.
			note: "markdown spec examples: HTML blocks, lazy lines, list items", format: "markdown", maxSize: 24,
			text: " <div>\n  *hello*\n         <foo><a>\n\n> # Foo\n> bar\nbaz\n\n-\n  foo\n-\n  ```\n  bar\n  ```\n-\n      baz\n\nThe number of windows in my house is\n14.  The number of doors is 6.\n",
		},
		{note: "markdown empty", format: "markdown", maxSize: 20, text: ""},
	} {
		params := m{"format": c.format, "max_size": c.maxSize, "overlap": c.overlap}
		if c.format == "" {
			params["format"] = "text"
		}
		if c.noParams {
			params = m{"max_size": c.maxSize}
		}
		k := m{"note": c.note, "source": "reference", "params": params, "text": c.text}
		maps.Copy(k, refText(c.text, c.format == "markdown", c.maxSize, c.overlap))
		out = append(out, k)
	}
	return out
}

func el(typ, text string, extra ...any) m {
	e := m{"type": typ}
	if text != "" {
		e["text"] = text
	}
	for i := 0; i+1 < len(extra); i += 2 {
		if k, ok := extra[i].(string); ok {
			e[k] = extra[i+1]
		}
	}
	return e
}

func kids(typ string, children ...any) m {
	return m{"type": typ, "children": children}
}

func documentCases() []any {
	box := func(x0, y0, x1, y1 float64) m { return m{"x0": x0, "y0": y0, "x1": x1, "y1": y1} }
	report := m{"elements": []any{
		el("page_header", "ACME Corp — confidential", "page", 1),
		el("title", "Annual report", "page", 1, "id", "body/0", "box", box(72, 60, 540, 90)),
		el("paragraph", "This report covers the year.", "page", 1, "id", "body/1"),
		el("heading", "Sales", "level", 1, "page", 1, "id", "body/2"),
		el("paragraph", "Sales rose by ten percent. Exports grew faster than the home market.", "page", 1, "id", "body/3",
			"box", box(72, 120.5, 540, 160)),
		m{"type": "table", "id": "body/4", "page": 2, "children": []any{
			kids("row", el("cell", "Quarter"), el("cell", "Revenue")),
			kids("row", el("cell", "Q1"), el("cell", "10")),
			kids("row", el("cell", "Q2"), el("cell", "20")),
			kids("row", el("cell", "Q3"), m{"type": "cell", "children": []any{el("paragraph", "30"), el("paragraph", "(restated)")}}),
		}},
		el("heading", "Regions", "level", 2, "page", 2, "id", "body/5"),
		el("list_item", "North: steady.", "page", 2, "id", "body/6"),
		el("list_item", "South: growing.", "page", 2, "id", "body/7"),
		el("heading", "Costs", "level", 1, "page", 3, "id", "body/8"),
		el("paragraph", "Costs fell.", "page", 3, "id", "body/9"),
		el("page_footer", "Page 3", "page", 3),
	}}
	slides := m{"elements": []any{
		m{"type": "group", "page": 1, "children": []any{
			el("heading", "Roadmap", "level", 1),
			el("paragraph", "Ship the first version."),
			el("paragraph", "Measure, then improve."),
		}},
		m{"type": "group", "page": 2, "children": []any{
			el("heading", "Risks", "level", 1),
			el("paragraph", ""),
			el("paragraph", "Late data. Few testers."),
		}},
	}}
	deep := m{"type": "paragraph", "text": "bottom"}
	for range 63 {
		deep = m{"type": "group", "children": []any{deep}}
	}
	chinese := m{"elements": []any{
		el("heading", "第一章 总则", "level", 1),
		el("paragraph", "为了规范管理，制定本办法。本办法适用于全体员工。"),
		el("heading", "第二章 附则", "level", 1),
		el("paragraph", "本办法自发布之日起施行。"),
	}}
	unknown := m{"elements": []any{
		el("sidenote", "A margin note."),
		m{"type": "slide_frame", "children": []any{el("paragraph", "Inside an unknown container.")}},
		el("heading", "No level given"),
		el("paragraph", "Under it."),
	}}
	type docCase struct {
		note    string
		doc     m
		maxSize int
		overlap int
		skip    []any
	}
	var out []any
	for _, c := range []docCase{
		{note: "report fits whole", doc: report, maxSize: 2000},
		{note: "report by sections", doc: report, maxSize: 120},
		{note: "report small chunks cut tables at rows and cells", doc: report, maxSize: 30},
		{note: "report with overlap", doc: report, maxSize: 80, overlap: 30},
		{note: "report keeps page headers and footers when skip is empty", doc: report, maxSize: 120, skip: []any{}},
		{note: "report skips tables and list items", doc: report, maxSize: 120, skip: []any{"table", "list_item"}},
		{note: "slides as groups with their pages", doc: slides, maxSize: 40},
		{note: "Chinese regulation by chapters", doc: chinese, maxSize: 30},
		{note: "Chinese regulation with overlap", doc: chinese, maxSize: 20, overlap: 8},
		{note: "unknown types read as text or groups; a heading without level is level 1", doc: unknown, maxSize: 40},
		{note: "elements 64 levels deep", doc: m{"elements": []any{deep}}, maxSize: 20},
		{note: "empty document", doc: m{"elements": []any{}}, maxSize: 20},
		{note: "overlap not below max_size", doc: chinese, maxSize: 5, overlap: 6},
	} {
		params := m{"max_size": c.maxSize, "overlap": c.overlap}
		skip := []string{"page_header", "page_footer"}
		if c.skip != nil {
			params["skip"] = c.skip
			skip = nil
			for _, s := range c.skip {
				if name, ok := s.(string); ok {
					skip = append(skip, name)
				}
			}
		}
		k := m{"note": c.note, "source": "reference", "params": params, "document": c.doc}
		maps.Copy(k, refDocument(c.doc, skip, c.maxSize, c.overlap))
		out = append(out, k)
	}
	return out
}

package ops

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// breakTests reads a UAX #29 test file of Unicode 17.0.0 (tests/sources/unicode, from
// https://www.unicode.org/Public/17.0.0/ucd/auxiliary/): each line's text and its inner boundaries as byte offsets.
func breakTests(t *testing.T, name string) []struct {
	text  string
	cuts  []int
	lineN int
} {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "tests", "sources", "unicode", name))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var out []struct {
		text  string
		cuts  []int
		lineN int
	}
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		n++
		line, _, _ := strings.Cut(sc.Text(), "#")
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		var b strings.Builder
		var cuts []int
		for _, fl := range fields {
			switch fl {
			case "÷":
				if b.Len() > 0 {
					cuts = append(cuts, b.Len())
				}
			case "×":
			default:
				r, err := strconv.ParseUint(fl, 16, 32)
				if err != nil {
					t.Fatalf("%s line %d: %v", name, n, err)
				}
				b.WriteRune(rune(r))
			}
		}
		s := b.String()
		cuts = slices.DeleteFunc(cuts, func(c int) bool { return c >= len(s) })
		out = append(out, struct {
			text  string
			cuts  []int
			lineN int
		}{s, cuts, n})
	}
	return out
}

func TestSentenceCutsFollowUAX29(t *testing.T) {
	for _, c := range breakTests(t, "SentenceBreakTest.txt") {
		if got := cuts(levelSentence, c.text); !slices.Equal(got, c.cuts) {
			t.Errorf("line %d %q: got %v, want %v", c.lineN, c.text, got, c.cuts)
		}
	}
}

func TestGraphemeCutsFollowUAX29(t *testing.T) {
	for _, c := range breakTests(t, "GraphemeBreakTest.txt") {
		if got := cuts(levelGrapheme, c.text); !slices.Equal(got, c.cuts) {
			t.Errorf("line %d %q: got %v, want %v", c.lineN, c.text, got, c.cuts)
		}
	}
}

// Words are cut only at UAX #29 word boundaries; white space and punctuation join a neighbouring word. (contract/openapi.yaml)
func TestWordCutsAreUAX29Boundaries(t *testing.T) {
	for _, c := range breakTests(t, "WordBreakTest.txt") {
		for _, g := range cuts(levelWord, c.text) {
			if !slices.Contains(c.cuts, g) {
				t.Errorf("line %d %q: cut %d is not a word boundary %v", c.lineN, c.text, g, c.cuts)
			}
		}
	}
}

func TestRuneIndexCountsCodePoints(t *testing.T) {
	s := strings.Repeat("a€𝐀", 40)
	x := newRuneIndex(s)
	n := 0
	for i := range s {
		if got := x.at(i); got != n {
			t.Fatalf("at(%d) = %d, want %d", i, got, n)
		}
		n++
	}
	if got := x.at(len(s)); got != n {
		t.Errorf("at(len) = %d, want %d", got, n)
	}
}

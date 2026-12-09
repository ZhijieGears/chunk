package ops

import (
	"unicode"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/clipperhouse/uax29/v2/sentences"
	"github.com/clipperhouse/uax29/v2/words"
)

// The levels a text is cut at, largest first (contract/openapi.yaml, info.description).
const (
	levelParagraph = iota
	levelLine
	levelSentence
	levelWord
	levelGrapheme
	levels
)

func cuts(level int, s string) []int {
	switch level {
	case levelParagraph:
		return paragraphCuts(s)
	case levelLine:
		return lineCuts(s)
	case levelSentence:
		var out []int
		it := sentences.FromString(s)
		for it.Next() {
			if it.Start() > 0 {
				out = append(out, it.Start())
			}
		}
		return out
	case levelWord:
		return wordStarts(s)
	default:
		var out []int
		it := graphemes.FromString(s)
		for it.Next() {
			if it.Start() > 0 {
				out = append(out, it.Start())
			}
		}
		return out
	}
}

// wordStarts gives where each UAX #29 word starts, after 0. The white space and the punctuation after a word belong
// to it, except opening punctuation (Unicode categories Ps and Pi), which belongs to the word after it. (contract/openapi.yaml)
func wordStarts(s string) []int {
	var out []int
	afterOpening := false
	it := words.FromString(s)
	for it.Next() {
		w := it.Value()
		r, _ := utf8.DecodeRuneInString(w)
		opening := unicode.In(r, unicode.Ps, unicode.Pi)
		if it.Start() > 0 && !afterOpening && !isSpace(w) && (opening || !unicode.IsPunct(r)) {
			out = append(out, it.Start())
		}
		afterOpening = opening
	}
	return out
}

// lineBreak gives the length of the line break at the start of s, or 0: \n, \r\n, \r, \v, \f, U+0085, U+2028 and
// U+2029 (the mandatory breaks of UAX #14). (contract/openapi.yaml)
func lineBreak(s string) int {
	if s == "" {
		return 0
	}
	switch s[0] {
	case '\n', '\v', '\f':
		return 1
	case '\r':
		if len(s) > 1 && s[1] == '\n' {
			return 2
		}
		return 1
	}
	if s[0] < utf8.RuneSelf {
		return 0
	}
	r, n := utf8.DecodeRuneInString(s)
	if r == 0x85 || r == 0x2028 || r == 0x2029 {
		return n
	}
	return 0
}

func lineCuts(s string) []int {
	var out []int
	for i := 0; i < len(s); {
		if n := lineBreak(s[i:]); n > 0 {
			i += n
			if i < len(s) {
				out = append(out, i)
			}
			continue
		}
		i++
	}
	return out
}

// paragraphCuts cuts after every run of line breaks and white space holding two line breaks or more, or U+2029. (contract/openapi.yaml)
func paragraphCuts(s string) []int {
	var out []int
	for i := 0; i < len(s); {
		n := lineBreak(s[i:])
		if n == 0 {
			i++
			continue
		}
		breaks, paragraph, j := 0, false, i
		for j < len(s) {
			if n := lineBreak(s[j:]); n > 0 {
				breaks++
				paragraph = paragraph || s[j:j+n] == " "
				j += n
				continue
			}
			r, size := utf8.DecodeRuneInString(s[j:])
			if !unicode.IsSpace(r) {
				break
			}
			j += size
		}
		if (breaks >= 2 || paragraph) && j < len(s) {
			out = append(out, j)
		}
		i = j
	}
	return out
}

func isSpace(s string) bool {
	for _, r := range s {
		if !unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

// trim gives the range [a, b) of s[a:b] without white space at either end (Unicode White_Space). (contract/openapi.yaml)
func trim(s string, a, b int) (int, int) {
	for a < b {
		r, n := utf8.DecodeRuneInString(s[a:b])
		if !unicode.IsSpace(r) {
			break
		}
		a += n
	}
	for b > a {
		r, n := utf8.DecodeLastRuneInString(s[a:b])
		if !unicode.IsSpace(r) {
			break
		}
		b -= n
	}
	return a, b
}

type runeIndex struct {
	s     string
	block []int
}

func newRuneIndex(s string) runeIndex {
	block := make([]int, len(s)/64+1)
	n := 0
	for i := 0; i < len(s); i++ {
		if i%64 == 0 {
			block[i/64] = n
		}
		if s[i]&0xC0 != 0x80 {
			n++
		}
	}
	if len(s)%64 == 0 {
		block[len(s)/64] = n
	}
	return runeIndex{s: s, block: block}
}

func (x runeIndex) at(b int) int {
	n := x.block[b/64]
	for i := b - b%64; i < b; i++ {
		if x.s[i]&0xC0 != 0x80 {
			n++
		}
	}
	return n
}

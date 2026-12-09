package ops

import (
	"testing"

	"github.com/ZhijieGears/gearkit/go/docstruct"
)

// In-process calls are not decoded, so the chunker itself stops at docstruct's depth. (contract/openapi.yaml too_deep)
func TestTooDeep(t *testing.T) {
	deep := docstruct.Element{Type: docstruct.Paragraph, Text: "bottom"}
	for range docstruct.MaxDepth - 1 {
		deep = docstruct.Element{Type: docstruct.Group, Children: []docstruct.Element{deep}}
	}
	if out, p := ChunkDocument([]docstruct.Element{deep}, nil, Options{MaxSize: 20}); p != "" || len(out) != 1 {
		t.Fatalf("%d levels: %v %q", docstruct.MaxDepth, out, p)
	}
	deep = docstruct.Element{Type: docstruct.Group, Children: []docstruct.Element{deep}}
	if out, p := ChunkDocument([]docstruct.Element{deep}, nil, Options{MaxSize: 20}); p != ProblemTooDeep || out != nil {
		t.Fatalf("%d levels: %v %q", docstruct.MaxDepth+1, out, p)
	}
}

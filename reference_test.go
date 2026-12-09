package chunk

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// referenceFile holds another chunker's outputs for the cases of one case file (launchpad docs/platform/gears.md
// section 2.4, differential checks kept as tests). An entry's differs says why its chunks are not this Gear's; skip
// says why the reference gave none.
type referenceFile struct {
	Reference struct {
		Name     string `json:"name"`
		Version  string `json:"version"`
		Runtime  string `json:"runtime"`
		Settings string `json:"settings"`
	} `json:"reference"`
	Cases   string `json:"cases"`
	Entries []struct {
		Note    string     `json:"note"`
		Chunks  []refChunk `json:"chunks"`
		Differs string     `json:"differs"`
		Skip    string     `json:"skip"`
	} `json:"entries"`
}

type refChunk struct {
	Text  string `json:"text"`
	Start *int   `json:"start"`
	End   *int   `json:"end"`
}

func sameChunks(ref, want []refChunk) bool {
	return slices.EqualFunc(ref, want, func(r, w refChunk) bool {
		if r.Text != w.Text {
			return false
		}
		return r.Start == nil || (w.Start != nil && *r.Start == *w.Start && *r.End == *w.End)
	})
}

// Every entry of a reference without differs gives exactly the chunks the case expects; an entry with differs gives
// other chunks (so the reason is still true). (contract/openapi.yaml)
func TestReferenceOutputs(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("tests", "sources", "*.json"))
	if len(files) == 0 {
		t.Fatal("no reference outputs in tests/sources")
	}
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var f referenceFile
		if err := json.Unmarshal(raw, &f); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if f.Reference.Name == "" || f.Reference.Version == "" || f.Reference.Runtime == "" {
			t.Errorf("%s: the reference header needs name, version and runtime", path)
		}
		cases := readCases(t, filepath.Join("tests", "cases", f.Cases))
		want := map[string][]refChunk{}
		for _, c := range cases.Cases {
			note, _ := c["note"].(string)
			chunks, _ := c["chunks"].([]any)
			want[note] = []refChunk{}
			for _, ch := range chunks {
				m, _ := ch.(map[string]any)
				text, _ := m["text"].(string)
				w := refChunk{Text: text}
				if spans, _ := m["spans"].([]any); len(spans) == 1 {
					s, _ := spans[0].(map[string]any)
					if _, ok := s["element"]; !ok {
						startN, _ := s["start"].(json.Number)
						endN, _ := s["end"].(json.Number)
						start, _ := startN.Int64()
						end, _ := endN.Int64()
						a, b := int(start), int(end)
						w.Start, w.End = &a, &b
					}
				}
				want[note] = append(want[note], w)
			}
		}
		for _, e := range f.Entries {
			w, ok := want[e.Note]
			switch {
			case !ok:
				t.Errorf("%s: no case %q in %s", path, e.Note, f.Cases)
			case e.Skip != "":
			case e.Differs == "" && !sameChunks(e.Chunks, w):
				t.Errorf("%s %q:\n reference %v\n case      %v", path, e.Note, e.Chunks, w)
			case e.Differs != "" && sameChunks(e.Chunks, w):
				t.Errorf("%s %q: the reference now agrees; drop differs", path, e.Note)
			}
		}
	}
}

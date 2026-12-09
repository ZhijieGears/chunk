package chunk

import (
	"context"
	_ "embed"
	"errors"
	"net/http"

	gearkit "github.com/ZhijieGears/gearkit/go"

	"github.com/ZhijieGears/chunk/gen"
	"github.com/ZhijieGears/chunk/ops"
)

//go:embed gear.yaml
var Manifest []byte

type Gear struct{}

var _ gen.Handler = (*Gear)(nil)

// New builds the Gear on the data installed in dataDir. Everything it builds from code or data is a load unit
// registered in the returned Units (launchpad docs/platform/performance.md section 2): data packages, raw files
// and the models of c.Models through Units.Data, the rest through gearkit.Unit; nothing is built at package
// initialization.
func New(dataDir string, c gearkit.Config) (*Gear, *gearkit.Units, error) {
	units := gearkit.NewUnits(c)
	if _, err := units.Data(dataDir, Manifest); err != nil {
		return nil, nil, err
	}
	g := &Gear{}
	if err := units.Start(); err != nil {
		return nil, nil, err
	}
	return g, units, nil
}

func Open(dataDir string, c gearkit.Config) (http.Handler, error) {
	g, _, err := New(dataDir, c)
	if err != nil {
		return nil, err
	}
	return Handler(g)
}

func Handler(g *Gear) (http.Handler, error) {
	srv, err := gen.NewServer(g,
		gen.WithErrorHandler(gearkit.ErrorHandler),
		gen.WithNotFound(gearkit.NotFound),
		gen.WithMethodNotAllowed(gearkit.MethodNotAllowed),
	)
	if err != nil {
		return nil, err
	}
	// ogen v1.27.0 generates no router, so no ServeHTTP, for a contract without operations.
	h, ok := any(srv).(http.Handler)
	if !ok {
		return nil, errors.New("contract/openapi.yaml has no operations yet")
	}
	return h, nil
}

func (g *Gear) ChunkText(_ context.Context, req *gen.ChunkTextRequest) (*gen.ChunkTextOK, error) {
	o := ops.Options{MaxSize: int(req.MaxSize), Overlap: int(req.Overlap.Or(0))}
	markdown := req.Format.Or(gen.ChunkTextRequestFormatText) == gen.ChunkTextRequestFormatMarkdown
	out := &gen.ChunkTextOK{Results: make([]gen.ChunkResult, len(req.Texts))}
	for i, t := range req.Texts {
		out.Results[i] = result(ops.ChunkText(t, markdown, o))
	}
	return out, nil
}

func (g *Gear) ChunkDocument(_ context.Context, req *gen.ChunkDocumentRequest) (*gen.ChunkDocumentOK, error) {
	o := ops.Options{MaxSize: int(req.MaxSize), Overlap: int(req.Overlap.Or(0))}
	skip := req.Skip
	if skip == nil {
		skip = []string{"page_header", "page_footer"}
	}
	out := &gen.ChunkDocumentOK{Results: make([]gen.ChunkResult, len(req.Documents))}
	for i, d := range req.Documents {
		out.Results[i] = result(ops.ChunkDocument(d.Elements, skip, o))
	}
	return out, nil
}

func result(chunks []ops.Chunk, problem string) gen.ChunkResult {
	r := gen.ChunkResult{Chunks: make([]gen.Chunk, len(chunks))}
	if problem != "" {
		r.Problem = gen.NewOptString(problem)
	}
	for i, c := range chunks {
		spans := make([]gen.Span, len(c.Spans))
		for j, s := range c.Spans {
			spans[j] = gen.Span(s)
		}
		r.Chunks[i] = gen.Chunk{Text: c.Text, Size: c.Size, Overlap: c.Overlap, Headings: c.Headings, Spans: spans}
	}
	return r
}

func (g *Gear) NewError(ctx context.Context, err error) *gen.ProblemStatusCode {
	p := gearkit.ProblemFor(ctx, err)
	return &gen.ProblemStatusCode{StatusCode: p.Status, Response: gen.Problem{
		Type: "about:blank", Status: p.Status, Code: p.Code, Retryable: p.Retryable,
		Detail: gen.NewOptString(p.Detail),
	}}
}

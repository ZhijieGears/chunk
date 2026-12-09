package own

import (
	"context"
	"encoding/json"

	gearkit "github.com/ZhijieGears/gearkit/go"

	"github.com/ZhijieGears/chunk"
	"github.com/ZhijieGears/chunk/gen"
)

var gear = func() *chunk.Gear {
	g, _, err := chunk.New("", gearkit.Config{})
	if err != nil {
		panic(err)
	}
	return g
}()

const failed = "failed"

func params(c map[string]any) map[string]any {
	p, _ := c["params"].(map[string]any)
	return p
}

func request(c map[string]any, field string, item any, into any) bool {
	r := map[string]any{field: []any{item}}
	for k, v := range params(c) {
		r[k] = v
	}
	b, err := json.Marshal(r)
	return err == nil && json.Unmarshal(b, into) == nil
}

func PrepareText(c map[string]any) any {
	var r gen.ChunkTextRequest
	if !request(c, "texts", c["text"], &r) {
		return nil
	}
	return &r
}

func Text(in any) any {
	r, ok := in.(*gen.ChunkTextRequest)
	if !ok {
		return failed
	}
	out, err := gear.ChunkText(context.Background(), r)
	if err != nil {
		return failed
	}
	return &out.Results[0]
}

func PrepareDocument(c map[string]any) any {
	var r gen.ChunkDocumentRequest
	if !request(c, "documents", c["document"], &r) {
		return nil
	}
	return &r
}

func Document(in any) any {
	r, ok := in.(*gen.ChunkDocumentRequest)
	if !ok {
		return failed
	}
	out, err := gear.ChunkDocument(context.Background(), r)
	if err != nil {
		return failed
	}
	return &out.Results[0]
}

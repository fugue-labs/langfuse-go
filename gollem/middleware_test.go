package langfuse

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/fugue-labs/gollem/core"
	"github.com/fugue-labs/gollem/ext/middleware"
	lf "github.com/fugue-labs/langfuse-go"
)

func TestMiddleware_TraceCreation(t *testing.T) {
	var mu sync.Mutex
	var batches []lf.IngestionBatch

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var batch lf.IngestionBatch
		json.NewDecoder(r.Body).Decode(&batch)
		mu.Lock()
		batches = append(batches, batch)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(lf.IngestionResponse{})
	}))
	defer srv.Close()

	client := lf.New(lf.WithBaseURL(srv.URL), lf.WithKeys("pk", "sk"))
	bp := lf.NewBatchProcessor(client,
		lf.WithFlushInterval(time.Hour),
		lf.WithMaxBatchSize(100),
	)

	mw := Middleware(bp)

	// Simulate a model request via the middleware.
	handler := mw.WrapRequest(func(ctx context.Context, messages []core.ModelMessage, settings *core.ModelSettings, params *core.ModelRequestParameters) (*core.ModelResponse, error) {
		return &core.ModelResponse{
			ModelName:    "test-model",
			Usage:        core.Usage{InputTokens: 10, OutputTokens: 20},
			FinishReason: core.FinishReasonStop,
			Parts:        []core.ModelResponsePart{core.TextPart{Content: "hello"}},
		}, nil
	})

	messages := []core.ModelMessage{
		core.ModelRequest{
			Parts: []core.ModelRequestPart{
				core.UserPromptPart{Content: "say hello"},
			},
		},
	}

	resp, err := handler(context.Background(), messages, nil, nil)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if resp.ModelName != "test-model" {
		t.Errorf("expected model name test-model, got %s", resp.ModelName)
	}

	// Flush and check the events.
	if err := bp.Flush(t.Context()); err != nil {
		t.Fatalf("flush: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()

	if len(batches) != 1 {
		t.Fatalf("expected 1 batch, got %d", len(batches))
	}

	events := batches[0].Batch
	if len(events) != 2 {
		t.Fatalf("expected 2 events (trace + generation), got %d", len(events))
	}

	if events[0].Type != "trace-create" {
		t.Errorf("expected first event to be trace-create, got %s", events[0].Type)
	}
	if events[1].Type != "generation-create" {
		t.Errorf("expected second event to be generation-create, got %s", events[1].Type)
	}
}

func TestMiddleware_ImplementsStreamMiddleware(t *testing.T) {
	client := lf.New()
	bp := lf.NewBatchProcessor(client, lf.WithFlushInterval(time.Hour))
	defer bp.Close()

	mw := Middleware(bp)
	// Verify the middleware implements StreamMiddleware.
	if _, ok := mw.(middleware.StreamMiddleware); !ok {
		t.Error("expected middleware to implement StreamMiddleware")
	}
}

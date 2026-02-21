// Package langfuse provides gollem middleware for automatic LangFuse tracing.
package langfuse

import (
	"context"
	"encoding/json"
	"time"

	"github.com/fugue-labs/gollem/core"
	"github.com/fugue-labs/gollem/ext/middleware"
	lf "github.com/fugue-labs/langfuse-go"
)

// Middleware returns a gollem StreamMiddleware that reports traces and
// generations to LangFuse via the given BatchProcessor.
func Middleware(processor *lf.BatchProcessor) middleware.StreamMiddleware {
	return &langfuseMiddleware{processor: processor}
}

type langfuseMiddleware struct {
	processor *lf.BatchProcessor
}

// traceIDKey is the context key for the current LangFuse trace ID.
type traceIDKey struct{}

// TraceIDFromContext returns the LangFuse trace ID from the context, if any.
func TraceIDFromContext(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(traceIDKey{}).(string)
	return id, ok
}

// WrapRequest implements middleware.Middleware.
func (m *langfuseMiddleware) WrapRequest(next middleware.RequestFunc) middleware.RequestFunc {
	return func(ctx context.Context, messages []core.ModelMessage, settings *core.ModelSettings, params *core.ModelRequestParameters) (*core.ModelResponse, error) {
		traceID, ok := TraceIDFromContext(ctx)
		if !ok {
			traceID = lf.NewID()
			ctx = context.WithValue(ctx, traceIDKey{}, traceID)
			m.processor.Enqueue(lf.TraceEvent{
				ID:        traceID,
				Name:      "gollem-request",
				Timestamp: time.Now().UTC(),
			})
		}

		genID := lf.NewID()
		startTime := time.Now().UTC()

		resp, err := next(ctx, messages, settings, params)

		endTime := time.Now().UTC()
		gen := lf.GenerationEvent{
			ID:        genID,
			TraceID:   traceID,
			Name:      "llm-call",
			StartTime: startTime,
			EndTime:   &endTime,
		}

		if err == nil && resp != nil {
			gen.Model = resp.ModelName
			gen.Input = summarizeMessages(messages)
			gen.Output = resp.TextContent()
			gen.Usage = &lf.Usage{
				Input:  resp.Usage.InputTokens,
				Output: resp.Usage.OutputTokens,
				Total:  resp.Usage.TotalTokens(),
				Unit:   "TOKENS",
			}
		}

		m.processor.Enqueue(gen)
		return resp, err
	}
}

// WrapStreamRequest implements middleware.StreamMiddleware.
func (m *langfuseMiddleware) WrapStreamRequest(next middleware.StreamRequestFunc) middleware.StreamRequestFunc {
	return func(ctx context.Context, messages []core.ModelMessage, settings *core.ModelSettings, params *core.ModelRequestParameters) (core.StreamedResponse, error) {
		traceID, ok := TraceIDFromContext(ctx)
		if !ok {
			traceID = lf.NewID()
			ctx = context.WithValue(ctx, traceIDKey{}, traceID)
			m.processor.Enqueue(lf.TraceEvent{
				ID:        traceID,
				Name:      "gollem-stream-request",
				Timestamp: time.Now().UTC(),
			})
		}

		genID := lf.NewID()
		startTime := time.Now().UTC()
		input := summarizeMessages(messages)

		stream, err := next(ctx, messages, settings, params)
		if err != nil {
			endTime := time.Now().UTC()
			m.processor.Enqueue(lf.GenerationEvent{
				ID:        genID,
				TraceID:   traceID,
				Name:      "llm-stream-call",
				StartTime: startTime,
				EndTime:   &endTime,
				Input:     input,
			})
			return nil, err
		}

		return &trackedStream{
			inner:     stream,
			processor: m.processor,
			traceID:   traceID,
			genID:     genID,
			startTime: startTime,
			input:     input,
		}, nil
	}
}

type trackedStream struct {
	inner     core.StreamedResponse
	processor *lf.BatchProcessor
	traceID   string
	genID     string
	startTime time.Time
	input     any
	ended     bool
}

func (t *trackedStream) Next() (core.ModelResponseStreamEvent, error) {
	event, err := t.inner.Next()
	if err != nil {
		t.finalize()
	}
	return event, err
}

func (t *trackedStream) Response() *core.ModelResponse { return t.inner.Response() }
func (t *trackedStream) Usage() core.Usage             { return t.inner.Usage() }

func (t *trackedStream) Close() error {
	err := t.inner.Close()
	t.finalize()
	return err
}

func (t *trackedStream) finalize() {
	if t.ended {
		return
	}
	t.ended = true

	endTime := time.Now().UTC()
	gen := lf.GenerationEvent{
		ID:        t.genID,
		TraceID:   t.traceID,
		Name:      "llm-stream-call",
		StartTime: t.startTime,
		EndTime:   &endTime,
		Input:     t.input,
	}

	usage := t.inner.Usage()
	gen.Usage = &lf.Usage{
		Input:  usage.InputTokens,
		Output: usage.OutputTokens,
		Total:  usage.TotalTokens(),
		Unit:   "TOKENS",
	}

	if resp := t.inner.Response(); resp != nil {
		gen.Model = resp.ModelName
		gen.Output = resp.TextContent()
	}

	t.processor.Enqueue(gen)
}

// summarizeMessages extracts a simplified representation of messages for tracing.
func summarizeMessages(messages []core.ModelMessage) any {
	var result []map[string]any
	for _, msg := range messages {
		switch m := msg.(type) {
		case core.ModelRequest:
			for _, part := range m.Parts {
				entry := map[string]any{}
				switch p := part.(type) {
				case core.SystemPromptPart:
					entry["role"] = "system"
					entry["content"] = p.Content
				case core.UserPromptPart:
					entry["role"] = "user"
					entry["content"] = p.Content
				case core.ToolReturnPart:
					entry["role"] = "tool"
					entry["tool"] = p.ToolName
					b, _ := json.Marshal(p.Content)
					entry["content"] = string(b)
				}
				if len(entry) > 0 {
					result = append(result, entry)
				}
			}
		case *core.ModelResponse:
			entry := map[string]any{
				"role":    "assistant",
				"content": m.TextContent(),
			}
			result = append(result, entry)
		}
	}
	return result
}

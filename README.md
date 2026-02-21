# langfuse-go

A Go SDK for [LangFuse](https://langfuse.com) observability. Report traces, spans, generations, and scores from your Go applications.

## Installation

```bash
go get github.com/fugue-labs/langfuse-go
```

## Quick Start

```go
package main

import (
    "context"
    "time"

    langfuse "github.com/fugue-labs/langfuse-go"
)

func main() {
    // Create a client with your LangFuse API keys.
    client := langfuse.New(
        langfuse.WithKeys("pk-lf-...", "sk-lf-..."),
        langfuse.WithBaseURL("https://cloud.langfuse.com"), // default
    )

    // Use the batch processor for async event ingestion.
    bp := langfuse.NewBatchProcessor(client,
        langfuse.WithFlushInterval(5*time.Second),
        langfuse.WithMaxBatchSize(50),
    )
    defer bp.Close()

    // Create a trace.
    traceID := langfuse.NewID()
    bp.Enqueue(langfuse.TraceEvent{
        ID:   traceID,
        Name: "my-agent-run",
    })

    // Log a generation.
    bp.Enqueue(langfuse.GenerationEvent{
        ID:      langfuse.NewID(),
        TraceID: traceID,
        Name:    "chat-completion",
        Model:   "gpt-4",
        Input:   "What is the meaning of life?",
        Output:  "42",
        Usage:   &langfuse.Usage{Input: 10, Output: 5, Total: 15, Unit: "TOKENS"},
    })

    // Or send events directly.
    client.Ingest(context.Background(), []langfuse.Event{
        langfuse.ScoreEvent{
            ID:      langfuse.NewID(),
            TraceID: traceID,
            Name:    "quality",
            Value:   0.95,
        },
    })
}
```

## Gollem Integration

The `gollem` sub-package provides middleware for automatic LLM tracing with [gollem](https://github.com/fugue-labs/gollem):

```go
import (
    langfuse "github.com/fugue-labs/langfuse-go"
    langfusemw "github.com/fugue-labs/langfuse-go/gollem"
    "github.com/fugue-labs/gollem/ext/middleware"
)

client := langfuse.New(langfuse.WithKeys("pk-lf-...", "sk-lf-..."))
bp := langfuse.NewBatchProcessor(client)
defer bp.Close()

// Wrap any gollem model with LangFuse tracing.
traced := middleware.Wrap(model, langfusemw.Middleware(bp))
```

Every LLM request through the wrapped model automatically creates a trace and generation event in LangFuse with model name, token usage, input/output, and latency.

## API Reference

### Client

- `New(opts ...Option) *Client` - Create a new client
- `WithBaseURL(url string)` - Set API base URL
- `WithKeys(publicKey, secretKey string)` - Set API keys
- `WithHTTPClient(hc *http.Client)` - Set custom HTTP client
- `Ingest(ctx, events []Event) error` - Send events directly

### BatchProcessor

- `NewBatchProcessor(client, opts ...BatchOption) *BatchProcessor` - Create processor
- `WithFlushInterval(d time.Duration)` - Set flush interval (default 5s)
- `WithMaxBatchSize(n int)` - Set max batch size (default 50)
- `Enqueue(event Event)` - Add event to batch
- `Flush(ctx) error` - Flush buffered events
- `Close() error` - Flush and stop

### Event Types

- `TraceEvent` - Top-level trace
- `SpanEvent` - Span observation within a trace
- `GenerationEvent` - LLM generation with model, usage, input/output
- `ScoreEvent` - Numeric score for a trace

## License

MIT

package langfuse

import (
	"encoding/json"
	"time"
)

// Event is the interface for all LangFuse ingestion events.
type Event interface {
	// EventType returns the LangFuse event type string (e.g. "trace-create").
	EventType() string

	// EventID returns the unique identifier for this event.
	EventID() string
}

// IngestionEvent wraps an Event with metadata for the batch ingestion API.
type IngestionEvent struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	Body      Event     `json:"body"`
	Metadata  any       `json:"metadata,omitempty"`
}

// IngestionBatch is the top-level request body for POST /api/public/ingestion.
type IngestionBatch struct {
	Batch    []IngestionEvent `json:"batch"`
	Metadata any              `json:"metadata,omitempty"`
}

// IngestionResponse is the response from the ingestion API.
type IngestionResponse struct {
	Successes []IngestionResult `json:"successes"`
	Errors    []IngestionResult `json:"errors"`
}

// IngestionResult is a single result within an IngestionResponse.
type IngestionResult struct {
	ID      string `json:"id"`
	Status  int    `json:"status"`
	Message string `json:"message,omitempty"`
	Error   string `json:"error,omitempty"`
}

// Usage tracks token counts for a generation.
type Usage struct {
	Input  int `json:"input,omitempty"`
	Output int `json:"output,omitempty"`
	Total  int `json:"total,omitempty"`
	Unit   string `json:"unit,omitempty"`
}

// TraceEvent creates or updates a trace.
type TraceEvent struct {
	ID        string         `json:"id"`
	Name      string         `json:"name,omitempty"`
	UserID    string         `json:"userId,omitempty"`
	SessionID string         `json:"sessionId,omitempty"`
	Input     any            `json:"input,omitempty"`
	Output    any            `json:"output,omitempty"`
	Metadata  map[string]any `json:"metadata,omitempty"`
	Tags      []string       `json:"tags,omitempty"`
	Release   string         `json:"release,omitempty"`
	Version   string         `json:"version,omitempty"`
	Public    *bool          `json:"public,omitempty"`
	Timestamp time.Time      `json:"timestamp,omitzero"`
}

func (e TraceEvent) EventType() string { return "trace-create" }
func (e TraceEvent) EventID() string   { return e.ID }

// SpanEvent creates or updates a span observation.
type SpanEvent struct {
	ID        string         `json:"id"`
	TraceID   string         `json:"traceId"`
	Name      string         `json:"name,omitempty"`
	Input     any            `json:"input,omitempty"`
	Output    any            `json:"output,omitempty"`
	Metadata  map[string]any `json:"metadata,omitempty"`
	StartTime time.Time      `json:"startTime,omitzero"`
	EndTime   *time.Time     `json:"endTime,omitempty"`
	Level     string         `json:"level,omitempty"`
	StatusMessage string     `json:"statusMessage,omitempty"`
	ParentObservationID string `json:"parentObservationId,omitempty"`
	Version   string         `json:"version,omitempty"`
}

func (e SpanEvent) EventType() string { return "span-create" }
func (e SpanEvent) EventID() string   { return e.ID }

// GenerationEvent creates or updates a generation observation.
type GenerationEvent struct {
	ID        string         `json:"id"`
	TraceID   string         `json:"traceId"`
	Name      string         `json:"name,omitempty"`
	Model     string         `json:"model,omitempty"`
	ModelParameters map[string]any `json:"modelParameters,omitempty"`
	Input     any            `json:"input,omitempty"`
	Output    any            `json:"output,omitempty"`
	Usage     *Usage         `json:"usage,omitempty"`
	Metadata  map[string]any `json:"metadata,omitempty"`
	StartTime time.Time      `json:"startTime,omitzero"`
	EndTime   *time.Time     `json:"endTime,omitempty"`
	Level     string         `json:"level,omitempty"`
	StatusMessage string     `json:"statusMessage,omitempty"`
	ParentObservationID string `json:"parentObservationId,omitempty"`
	CompletionStartTime *time.Time `json:"completionStartTime,omitempty"`
	Version   string         `json:"version,omitempty"`
}

func (e GenerationEvent) EventType() string { return "generation-create" }
func (e GenerationEvent) EventID() string   { return e.ID }

// ScoreEvent creates a score for a trace.
type ScoreEvent struct {
	ID        string  `json:"id"`
	TraceID   string  `json:"traceId"`
	Name      string  `json:"name"`
	Value     float64 `json:"value"`
	Comment   string  `json:"comment,omitempty"`
	ObservationID string `json:"observationId,omitempty"`
}

func (e ScoreEvent) EventType() string { return "score-create" }
func (e ScoreEvent) EventID() string   { return e.ID }

// MarshalJSON implements custom JSON marshaling for IngestionEvent to inline
// event body fields alongside the wrapper fields.
func (ie IngestionEvent) MarshalJSON() ([]byte, error) {
	type wrapper struct {
		ID        string    `json:"id"`
		Type      string    `json:"type"`
		Timestamp time.Time `json:"timestamp"`
		Body      Event     `json:"body"`
		Metadata  any       `json:"metadata,omitempty"`
	}
	return json.Marshal(wrapper{
		ID:        ie.ID,
		Type:      ie.Type,
		Timestamp: ie.Timestamp,
		Body:      ie.Body,
		Metadata:  ie.Metadata,
	})
}

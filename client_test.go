package langfuse

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNew_Defaults(t *testing.T) {
	c := New()
	if c.baseURL != DefaultBaseURL {
		t.Errorf("expected default base URL %q, got %q", DefaultBaseURL, c.baseURL)
	}
	if c.httpClient != http.DefaultClient {
		t.Error("expected default HTTP client")
	}
}

func TestNew_WithOptions(t *testing.T) {
	hc := &http.Client{Timeout: 30 * time.Second}
	c := New(
		WithBaseURL("https://custom.langfuse.com"),
		WithKeys("pk", "sk"),
		WithHTTPClient(hc),
	)
	if c.baseURL != "https://custom.langfuse.com" {
		t.Errorf("unexpected base URL: %s", c.baseURL)
	}
	if c.publicKey != "pk" {
		t.Errorf("unexpected public key: %s", c.publicKey)
	}
	if c.secretKey != "sk" {
		t.Errorf("unexpected secret key: %s", c.secretKey)
	}
	if c.httpClient != hc {
		t.Error("unexpected HTTP client")
	}
}

// rawBatch is used server-side to decode the ingestion request without needing
// to unmarshal the Event interface.
type rawBatch struct {
	Batch []struct {
		ID        string          `json:"id"`
		Type      string          `json:"type"`
		Timestamp string          `json:"timestamp"`
		Body      json.RawMessage `json:"body"`
	} `json:"batch"`
}

func TestIngest_RequestFormat(t *testing.T) {
	var received rawBatch
	var receivedAuth string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/api/public/ingestion" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("unexpected content type: %s", ct)
		}
		user, pass, ok := r.BasicAuth()
		if !ok {
			t.Error("expected basic auth")
		}
		receivedAuth = user + ":" + pass

		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &received); err != nil {
			t.Fatalf("unmarshal body: %v", err)
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(IngestionResponse{
			Successes: []IngestionResult{{ID: "1", Status: 201}},
		})
	}))
	defer srv.Close()

	c := New(
		WithBaseURL(srv.URL),
		WithKeys("test-public", "test-secret"),
	)

	events := []Event{
		TraceEvent{ID: "trace-1", Name: "test-trace"},
		GenerationEvent{
			ID:      "gen-1",
			TraceID: "trace-1",
			Name:    "chat",
			Model:   "gpt-4",
			Usage:   &Usage{Input: 100, Output: 50, Total: 150, Unit: "TOKENS"},
		},
	}

	if err := c.Ingest(context.Background(), events); err != nil {
		t.Fatalf("Ingest: %v", err)
	}

	if receivedAuth != "test-public:test-secret" {
		t.Errorf("unexpected auth: %s", receivedAuth)
	}
	if len(received.Batch) != 2 {
		t.Fatalf("expected 2 batch items, got %d", len(received.Batch))
	}
	if received.Batch[0].Type != "trace-create" {
		t.Errorf("expected trace-create, got %s", received.Batch[0].Type)
	}
	if received.Batch[1].Type != "generation-create" {
		t.Errorf("expected generation-create, got %s", received.Batch[1].Type)
	}

	// Verify generation body contains expected fields.
	var genBody map[string]any
	if err := json.Unmarshal(received.Batch[1].Body, &genBody); err != nil {
		t.Fatalf("unmarshal generation body: %v", err)
	}
	if genBody["model"] != "gpt-4" {
		t.Errorf("expected model gpt-4, got %v", genBody["model"])
	}
	if genBody["traceId"] != "trace-1" {
		t.Errorf("expected traceId trace-1, got %v", genBody["traceId"])
	}
}

func TestIngest_ErrorResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	c := New(WithBaseURL(srv.URL), WithKeys("pk", "sk"))
	err := c.Ingest(context.Background(), []Event{TraceEvent{ID: "t1"}})
	if err == nil {
		t.Fatal("expected error for 500 response")
	}
}

func TestIngest_PartialErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(IngestionResponse{
			Errors: []IngestionResult{{ID: "1", Status: 400, Error: "bad event"}},
		})
	}))
	defer srv.Close()

	c := New(WithBaseURL(srv.URL), WithKeys("pk", "sk"))
	err := c.Ingest(context.Background(), []Event{TraceEvent{ID: "t1"}})
	if err == nil {
		t.Fatal("expected error for partial failures")
	}
}

func TestNewID(t *testing.T) {
	id1 := NewID()
	id2 := NewID()
	if id1 == "" || id2 == "" {
		t.Error("NewID returned empty string")
	}
	if id1 == id2 {
		t.Error("NewID returned duplicate IDs")
	}
}

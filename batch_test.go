package langfuse

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestBatchProcessor_EnqueueAndFlush(t *testing.T) {
	var mu sync.Mutex
	var received []IngestionBatch

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var batch IngestionBatch
		json.NewDecoder(r.Body).Decode(&batch)
		mu.Lock()
		received = append(received, batch)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(IngestionResponse{})
	}))
	defer srv.Close()

	c := New(WithBaseURL(srv.URL), WithKeys("pk", "sk"))
	bp := NewBatchProcessor(c,
		WithFlushInterval(time.Hour), // disable periodic flush
		WithMaxBatchSize(100),        // disable auto-flush on size
	)

	bp.Enqueue(TraceEvent{ID: "t1", Name: "trace1"})
	bp.Enqueue(GenerationEvent{ID: "g1", TraceID: "t1", Model: "gpt-4"})

	if err := bp.Flush(t.Context()); err != nil {
		t.Fatalf("Flush: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(received) != 1 {
		t.Fatalf("expected 1 batch, got %d", len(received))
	}
	if len(received[0].Batch) != 2 {
		t.Errorf("expected 2 events, got %d", len(received[0].Batch))
	}
}

func TestBatchProcessor_AutoFlushOnMaxSize(t *testing.T) {
	var flushCount atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flushCount.Add(1)
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(IngestionResponse{})
	}))
	defer srv.Close()

	c := New(WithBaseURL(srv.URL), WithKeys("pk", "sk"))
	bp := NewBatchProcessor(c,
		WithFlushInterval(time.Hour), // disable periodic flush
		WithMaxBatchSize(3),
	)
	defer bp.Close()

	bp.Enqueue(TraceEvent{ID: "t1"})
	bp.Enqueue(TraceEvent{ID: "t2"})
	bp.Enqueue(TraceEvent{ID: "t3"}) // should trigger auto-flush

	// Wait briefly for the auto-flush goroutine to fire.
	time.Sleep(100 * time.Millisecond)

	if count := flushCount.Load(); count < 1 {
		t.Errorf("expected at least 1 auto-flush, got %d", count)
	}
}

func TestBatchProcessor_PeriodicFlush(t *testing.T) {
	var flushCount atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flushCount.Add(1)
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(IngestionResponse{})
	}))
	defer srv.Close()

	c := New(WithBaseURL(srv.URL), WithKeys("pk", "sk"))
	bp := NewBatchProcessor(c,
		WithFlushInterval(50*time.Millisecond),
		WithMaxBatchSize(100),
	)

	bp.Enqueue(TraceEvent{ID: "t1"})

	// Wait for periodic flush to fire.
	time.Sleep(200 * time.Millisecond)

	if err := bp.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if count := flushCount.Load(); count < 1 {
		t.Errorf("expected at least 1 periodic flush, got %d", count)
	}
}

func TestBatchProcessor_Close(t *testing.T) {
	var mu sync.Mutex
	var totalEvents int

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var batch IngestionBatch
		json.NewDecoder(r.Body).Decode(&batch)
		mu.Lock()
		totalEvents += len(batch.Batch)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(IngestionResponse{})
	}))
	defer srv.Close()

	c := New(WithBaseURL(srv.URL), WithKeys("pk", "sk"))
	bp := NewBatchProcessor(c,
		WithFlushInterval(time.Hour),
		WithMaxBatchSize(100),
	)

	bp.Enqueue(TraceEvent{ID: "t1"})
	bp.Enqueue(TraceEvent{ID: "t2"})

	if err := bp.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if totalEvents != 2 {
		t.Errorf("expected 2 events flushed on close, got %d", totalEvents)
	}
}

func TestBatchProcessor_FlushEmpty(t *testing.T) {
	c := New(WithKeys("pk", "sk"))
	bp := NewBatchProcessor(c,
		WithFlushInterval(time.Hour),
		WithMaxBatchSize(100),
	)
	defer bp.Close()

	// Flushing an empty buffer should be a no-op.
	if err := bp.Flush(t.Context()); err != nil {
		t.Fatalf("Flush empty: %v", err)
	}
}

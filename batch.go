package langfuse

import (
	"context"
	"sync"
	"time"
)

const (
	defaultFlushInterval = 5 * time.Second
	defaultMaxBatchSize  = 50
)

// BatchProcessor batches events and flushes them periodically or when full.
type BatchProcessor struct {
	client   *Client
	events   []Event
	mu       sync.Mutex
	interval time.Duration
	maxSize  int
	done     chan struct{}
	wg       sync.WaitGroup
}

// BatchOption configures a BatchProcessor.
type BatchOption func(*BatchProcessor)

// WithFlushInterval sets the automatic flush interval.
func WithFlushInterval(d time.Duration) BatchOption {
	return func(b *BatchProcessor) {
		b.interval = d
	}
}

// WithMaxBatchSize sets the maximum batch size before auto-flush.
func WithMaxBatchSize(n int) BatchOption {
	return func(b *BatchProcessor) {
		b.maxSize = n
	}
}

// NewBatchProcessor creates a new batch processor that periodically flushes
// events to LangFuse.
func NewBatchProcessor(client *Client, opts ...BatchOption) *BatchProcessor {
	b := &BatchProcessor{
		client:   client,
		interval: defaultFlushInterval,
		maxSize:  defaultMaxBatchSize,
		done:     make(chan struct{}),
	}
	for _, opt := range opts {
		opt(b)
	}
	b.wg.Add(1)
	go b.run()
	return b
}

func (b *BatchProcessor) run() {
	defer b.wg.Done()
	ticker := time.NewTicker(b.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			_ = b.Flush(context.Background())
		case <-b.done:
			return
		}
	}
}

// Enqueue adds an event to the batch. If the batch reaches maxSize, it is
// flushed automatically.
func (b *BatchProcessor) Enqueue(event Event) {
	b.mu.Lock()
	b.events = append(b.events, event)
	shouldFlush := len(b.events) >= b.maxSize
	b.mu.Unlock()

	if shouldFlush {
		_ = b.Flush(context.Background())
	}
}

// Flush sends all buffered events to LangFuse and clears the buffer.
func (b *BatchProcessor) Flush(ctx context.Context) error {
	b.mu.Lock()
	if len(b.events) == 0 {
		b.mu.Unlock()
		return nil
	}
	events := b.events
	b.events = nil
	b.mu.Unlock()

	return b.client.Ingest(ctx, events)
}

// Close flushes remaining events and stops the background ticker.
func (b *BatchProcessor) Close() error {
	close(b.done)
	b.wg.Wait()
	return b.Flush(context.Background())
}

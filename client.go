// Package langfuse provides a Go SDK for the LangFuse observability platform.
//
// It supports batch ingestion of traces, spans, generations, and scores
// via the LangFuse public API.
package langfuse

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const (
	// DefaultBaseURL is the default LangFuse cloud endpoint.
	DefaultBaseURL = "https://cloud.langfuse.com"
)

// Client communicates with the LangFuse API.
type Client struct {
	baseURL    string
	publicKey  string
	secretKey  string
	httpClient *http.Client
}

// Option configures a Client.
type Option func(*Client)

// WithBaseURL sets the LangFuse API base URL.
func WithBaseURL(url string) Option {
	return func(c *Client) {
		c.baseURL = url
	}
}

// WithHTTPClient sets a custom HTTP client.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		c.httpClient = hc
	}
}

// WithKeys sets the public and secret API keys.
func WithKeys(publicKey, secretKey string) Option {
	return func(c *Client) {
		c.publicKey = publicKey
		c.secretKey = secretKey
	}
}

// New creates a new LangFuse client.
func New(opts ...Option) *Client {
	c := &Client{
		baseURL:    DefaultBaseURL,
		httpClient: http.DefaultClient,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Ingest sends a batch of events to LangFuse.
func (c *Client) Ingest(ctx context.Context, events []Event) error {
	batch := IngestionBatch{
		Batch: make([]IngestionEvent, len(events)),
	}
	now := time.Now().UTC()
	for i, ev := range events {
		batch.Batch[i] = IngestionEvent{
			ID:        newUUID(),
			Type:      ev.EventType(),
			Timestamp: now,
			Body:      ev,
		}
	}
	return c.ingestBatch(ctx, batch)
}

// IngestBatch sends a pre-built IngestionBatch to LangFuse.
func (c *Client) IngestBatch(ctx context.Context, batch IngestionBatch) error {
	return c.ingestBatch(ctx, batch)
}

func (c *Client) ingestBatch(ctx context.Context, batch IngestionBatch) error {
	body, err := json.Marshal(batch)
	if err != nil {
		return fmt.Errorf("langfuse: marshal batch: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/public/ingestion", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("langfuse: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(c.publicKey, c.secretKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("langfuse: send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusMultiStatus {
		return fmt.Errorf("langfuse: unexpected status %d", resp.StatusCode)
	}

	var result IngestionResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("langfuse: decode response: %w", err)
	}
	if len(result.Errors) > 0 {
		return fmt.Errorf("langfuse: ingestion returned %d errors: %s", len(result.Errors), result.Errors[0].Error)
	}
	return nil
}

// NewID generates a new unique ID for use in events.
func NewID() string {
	return newUUID()
}

// newUUID generates a v4 UUID without external dependencies.
func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 2
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

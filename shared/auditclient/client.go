package auditclient

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/kelompok10/kantin-platform/shared/middleware"
	"github.com/kelompok10/kantin-platform/shared/observability"
)

// Record represents a standardized append-only audit entry.
type Record struct {
	AuditID    string `json:"audit_id"`
	ActorID    string `json:"actor_id"`
	ActorRole  string `json:"actor_role"`
	Action     string `json:"action"`
	EntityType string `json:"entity_type"`
	EntityID   string `json:"entity_id"`
	BeforeData any    `json:"before_data"`
	AfterData  any    `json:"after_data"`
	SourceIP   string `json:"source_ip"`
	RequestID  string `json:"request_id"`
	TraceID    string `json:"trace_id"`
	OccurredAt string `json:"occurred_at"`
	Result     string `json:"result"`
}

// Client sends audit events to Audit Service asynchronously or synchronously with timeout/retry.
type Client struct {
	BaseURL    string
	HTTPClient *http.Client
	Logger     *slog.Logger
}

// New creates an audit HTTP client with a strict timeout so audit failure never crashes business services.
func New(baseURL string, logger *slog.Logger) *Client {
	return &Client{
		BaseURL:    baseURL,
		HTTPClient: &http.Client{Timeout: 3 * time.Second},
		Logger:     logger,
	}
}

// Emit builds and dispatches an audit record non-fatally.
func (c *Client) Emit(ctx context.Context, rec Record) {
	if c == nil || c.BaseURL == "" {
		return
	}
	if rec.AuditID == "" {
		rec.AuditID = uuid.NewString()
	}
	if rec.OccurredAt == "" {
		rec.OccurredAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if rec.RequestID == "" {
		rec.RequestID = observability.RequestIDFromContext(ctx)
	}
	if rec.TraceID == "" {
		rec.TraceID = observability.TraceIDFromContext(ctx)
	}
	if rec.Result == "" {
		rec.Result = "success"
	}

	body, err := json.Marshal(rec)
	if err != nil {
		return
	}

	// Idempotent write (audit_id primary key) with bounded retries.
	backoff := 150 * time.Millisecond
	for attempt := 1; attempt <= 2; attempt++ {
		reqCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, c.BaseURL+"/audit", bytes.NewReader(body))
		if err != nil {
			cancel()
			return
		}
		req.Header.Set("Content-Type", "application/json")
		middleware.InjectOutbound(ctx, req)

		resp, err := c.HTTPClient.Do(req)
		cancel()
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode < 300 {
				return
			}
		}
		time.Sleep(backoff)
		backoff *= 2
	}
	observability.LogWithTrace(ctx, c.Logger, slog.LevelWarn, "audit service tidak terjangkau, degradasi aman",
		"action", rec.Action, "entity_id", rec.EntityID)
}

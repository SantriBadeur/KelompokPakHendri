package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kelompok10/kantin-platform/shared/observability"
	"github.com/nats-io/nats.go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const (
	StreamName     = "KANTIN"
	StreamSubjects = "kantin.>"
)

// Envelope mirrors the Data Engineering Bronze contract with trace_id and request_id added.
type Envelope struct {
	EventID    string          `json:"event_id"`
	Subject    string          `json:"subject"`
	OccurredAt string          `json:"occurred_at"`
	Producer   string          `json:"producer"`
	TraceID    string          `json:"trace_id"`
	RequestID  string          `json:"request_id"`
	Data       json.RawMessage `json:"data"`
}

// Client wraps NATS connection and JetStream context.
type Client struct {
	NC       *nats.Conn
	JS       nats.JetStreamContext
	Producer string
	Logger   *slog.Logger
}

// Connect establishes a resilient NATS JetStream connection and ensures KANTIN stream exists.
func Connect(ctx context.Context, url, producer string, logger *slog.Logger) (*Client, error) {
	var lastErr error
	for attempt := 1; attempt <= 30; attempt++ {
		nc, err := nats.Connect(url, nats.MaxReconnects(-1), nats.ReconnectWait(2*time.Second))
		if err == nil {
			js, jerr := nc.JetStream()
			if jerr == nil {
				if _, serr := js.StreamInfo(StreamName); serr != nil {
					_, _ = js.AddStream(&nats.StreamConfig{
						Name:     StreamName,
						Subjects: []string{StreamSubjects},
						Storage:  nats.FileStorage,
						MaxMsgs:  2_000_000,
						MaxAge:   7 * 24 * time.Hour,
					})
				}
				return &Client{NC: nc, JS: js, Producer: producer, Logger: logger}, nil
			}
			nc.Close()
			lastErr = jerr
		} else {
			lastErr = err
		}
		logger.Warn("menunggu NATS JetStream", "attempt", attempt, "error", lastErr)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return nil, fmt.Errorf("gagal terhubung ke NATS: %w", lastErr)
}

// Close drains and closes the NATS connection.
func (c *Client) Close() {
	if c != nil && c.NC != nil {
		_ = c.NC.Drain()
		c.NC.Close()
	}
}

// Publish marshals an Envelope with W3C TraceContext headers and retries transiently.
func (c *Client) Publish(ctx context.Context, subject string, data any, eventID string) (Envelope, error) {
	if eventID == "" {
		eventID = uuid.NewString()
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return Envelope{}, err
	}
	tracer := otel.Tracer(c.Producer)
	ctx, span := tracer.Start(ctx, "nats.publish "+subject, trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(attribute.String("messaging.system", "nats"), attribute.String("messaging.destination", subject)))
	defer span.End()

	env := Envelope{
		EventID:    eventID,
		Subject:    subject,
		OccurredAt: time.Now().UTC().Format(time.RFC3339Nano),
		Producer:   c.Producer,
		TraceID:    observability.TraceIDFromContext(ctx),
		RequestID:  observability.RequestIDFromContext(ctx),
		Data:       raw,
	}
	return env, c.PublishEnvelope(ctx, env)
}

// PublishEnvelope publishes an already-constructed Envelope with exponential backoff retry.
func (c *Client) PublishEnvelope(ctx context.Context, env Envelope) error {
	body, err := json.Marshal(env)
	if err != nil {
		return err
	}
	msg := nats.NewMsg(env.Subject)
	msg.Data = body
	msg.Header = nats.Header{}

	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	for k, v := range carrier {
		msg.Header.Set(k, v)
	}
	if env.RequestID != "" {
		msg.Header.Set("X-Request-ID", env.RequestID)
	}
	msg.Header.Set("Nats-Msg-Id", env.EventID)

	var lastErr error
	backoff := 200 * time.Millisecond
	for attempt := 1; attempt <= 4; attempt++ {
		if _, err := c.JS.PublishMsg(msg); err == nil {
			observability.LogWithTrace(ctx, c.Logger, slog.LevelInfo, "event dipublikasikan",
				"subject", env.Subject, "event_id", env.EventID)
			return nil
		} else {
			lastErr = err
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
				backoff *= 2
			}
		}
	}
	return fmt.Errorf("publish %s gagal: %w", env.Subject, lastErr)
}

// Handler processes a single JetStream envelope with propagated trace context.
type Handler func(ctx context.Context, env Envelope) error

// Consume runs a durable pull consumer extracting W3C TraceContext from NATS headers.
func (c *Client) Consume(ctx context.Context, subject, durable string, handler Handler) {
	sub, err := c.JS.PullSubscribe(subject, durable, nats.BindStream(StreamName))
	if err != nil {
		c.Logger.Error("gagal pull_subscribe", "subject", subject, "durable", durable, "error", err)
		return
	}
	c.Logger.Info("konsumen NATS siap", "subject", subject, "durable", durable)
	tracer := otel.Tracer(c.Producer)

	for {
		if ctx.Err() != nil {
			return
		}
		msgs, err := sub.Fetch(10, nats.MaxWait(3*time.Second))
		if err != nil {
			if errors.Is(err, nats.ErrTimeout) || errors.Is(err, context.DeadlineExceeded) {
				continue
			}
			c.Logger.Warn("fetch NATS error", "subject", subject, "error", err)
			time.Sleep(1500 * time.Millisecond)
			continue
		}
		for _, m := range msgs {
			c.processMsg(ctx, tracer, m, handler)
		}
	}
}

func (c *Client) processMsg(parentCtx context.Context, tracer trace.Tracer, m *nats.Msg, handler Handler) {
	var env Envelope
	if err := json.Unmarshal(m.Data, &env); err != nil {
		c.Logger.Error("pesan NATS invalid JSON, terminasi", "subject", m.Subject, "error", err)
		_ = m.Term()
		return
	}

	carrier := propagation.MapCarrier{}
	for k, vals := range m.Header {
		if len(vals) > 0 {
			carrier[strings.ToLower(k)] = vals[0]
		}
	}
	msgCtx := otel.GetTextMapPropagator().Extract(parentCtx, carrier)
	reqID := env.RequestID
	if hReq := m.Header.Get("X-Request-ID"); hReq != "" {
		reqID = hReq
	}
	if reqID != "" {
		msgCtx = observability.WithRequestID(msgCtx, reqID)
	}

	msgCtx, span := tracer.Start(msgCtx, "nats.consume "+m.Subject,
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(
			attribute.String("messaging.system", "nats"),
			attribute.String("messaging.destination", m.Subject),
			attribute.String("messaging.message_id", env.EventID),
		),
	)
	defer span.End()

	procCtx, cancel := context.WithTimeout(msgCtx, 10*time.Second)
	defer cancel()

	if err := handler(procCtx, env); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		observability.LogWithTrace(msgCtx, c.Logger, slog.LevelError, "konsumen gagal proses event, nak",
			"subject", m.Subject, "event_id", env.EventID, "error", err)
		_ = m.NakWithDelay(2 * time.Second)
		return
	}
	if err := m.Ack(); err != nil {
		observability.LogWithTrace(msgCtx, c.Logger, slog.LevelWarn, "ack gagal", "event_id", env.EventID, "error", err)
	}
}

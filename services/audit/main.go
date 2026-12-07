package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kelompok10/kantin-platform/shared/db"
	"github.com/kelompok10/kantin-platform/shared/messaging"
	"github.com/kelompok10/kantin-platform/shared/middleware"
	"github.com/kelompok10/kantin-platform/shared/observability"
)

type AuditRecord struct {
	AuditID    string          `json:"audit_id"`
	ActorID    string          `json:"actor_id"`
	ActorRole  string          `json:"actor_role"`
	Action     string          `json:"action"`
	EntityType string          `json:"entity_type"`
	EntityID   string          `json:"entity_id"`
	BeforeData json.RawMessage `json:"before_data"`
	AfterData  json.RawMessage `json:"after_data"`
	SourceIP   string          `json:"source_ip"`
	RequestID  string          `json:"request_id"`
	TraceID    string          `json:"trace_id"`
	OccurredAt string          `json:"occurred_at"`
	Result     string          `json:"result"`
}

type Server struct {
	pool   *pgxpool.Pool
	nats   *messaging.Client
	logger *slog.Logger
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.pool.Ping(ctx); err != nil {
		middleware.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "unhealthy", "service": "audit-service", "error": err.Error()})
		return
	}
	natsOK := s.nats != nil && s.nats.NC != nil && s.nats.NC.IsConnected()
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "audit-service", "nats_connected": natsOK})
}

func (s *Server) handleCreateAudit(w http.ResponseWriter, r *http.Request) {
	var rec AuditRecord
	if err := json.NewDecoder(r.Body).Decode(&rec); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "payload JSON tidak valid")
		return
	}
	if rec.AuditID == "" {
		rec.AuditID = uuid.NewString()
	}
	if rec.ActorID == "" || rec.Action == "" || rec.EntityType == "" || rec.EntityID == "" {
		middleware.WriteError(w, http.StatusBadRequest, "actor_id, action, entity_type, dan entity_id wajib diisi")
		return
	}
	if rec.ActorRole == "" {
		rec.ActorRole = "system"
	}
	if rec.Result == "" {
		rec.Result = "success"
	}
	if rec.RequestID == "" {
		rec.RequestID = observability.RequestIDFromContext(r.Context())
	}
	if rec.TraceID == "" {
		rec.TraceID = observability.TraceIDFromContext(r.Context())
	}
	occTime := time.Now().UTC()
	if rec.OccurredAt != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, rec.OccurredAt); err == nil {
			occTime = parsed.UTC()
		}
	}
	rec.OccurredAt = occTime.Format(time.RFC3339Nano)

	var beforeArg, afterArg any
	if len(rec.BeforeData) > 0 && string(rec.BeforeData) != "null" {
		beforeArg = string(rec.BeforeData)
	}
	if len(rec.AfterData) > 0 && string(rec.AfterData) != "null" {
		afterArg = string(rec.AfterData)
	}

	tag, err := s.pool.Exec(r.Context(),
		`INSERT INTO audit_records
		(audit_id, actor_id, actor_role, action, entity_type, entity_id, before_data, after_data, source_ip, request_id, trace_id, occurred_at, result)
		VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8::jsonb,$9,$10,$11,$12,$13)
		ON CONFLICT (audit_id) DO NOTHING`,
		rec.AuditID, rec.ActorID, rec.ActorRole, rec.Action, rec.EntityType, rec.EntityID,
		beforeArg, afterArg, rec.SourceIP, rec.RequestID, rec.TraceID, occTime, rec.Result,
	)
	if err != nil {
		observability.LogWithTrace(r.Context(), s.logger, slog.LevelError, "gagal menyimpan audit record", "error", err)
		middleware.WriteError(w, http.StatusInternalServerError, "gagal menyimpan audit record")
		return
	}

	if tag.RowsAffected() > 0 && s.nats != nil {
		if _, perr := s.nats.Publish(r.Context(), "kantin.audit.recorded", rec, rec.AuditID); perr != nil {
			observability.LogWithTrace(r.Context(), s.logger, slog.LevelWarn, "gagal publish event audit", "error", perr)
		}
	}

	middleware.WriteJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleListAudit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 50
	if l, err := strconv.Atoi(q.Get("limit")); err == nil && l > 0 && l <= 200 {
		limit = l
	}
	actorID := q.Get("actor_id")
	action := q.Get("action")
	entityType := q.Get("entity_type")
	traceID := q.Get("trace_id")

	rows, err := s.pool.Query(r.Context(),
		`SELECT audit_id::text, actor_id, actor_role, action, entity_type, entity_id,
		        before_data, after_data, source_ip, request_id, trace_id, occurred_at, result
		 FROM audit_records
		 WHERE ($1 = '' OR actor_id = $1)
		   AND ($2 = '' OR action = $2)
		   AND ($3 = '' OR entity_type = $3)
		   AND ($4 = '' OR trace_id = $4)
		 ORDER BY occurred_at DESC
		 LIMIT $5`,
		actorID, action, entityType, traceID, limit,
	)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal mengambil audit records")
		return
	}
	defer rows.Close()

	items := make([]AuditRecord, 0)
	for rows.Next() {
		var rec AuditRecord
		var occ time.Time
		var beforeBytes, afterBytes []byte
		if err := rows.Scan(&rec.AuditID, &rec.ActorID, &rec.ActorRole, &rec.Action, &rec.EntityType, &rec.EntityID,
			&beforeBytes, &afterBytes, &rec.SourceIP, &rec.RequestID, &rec.TraceID, &occ, &rec.Result); err != nil {
			middleware.WriteError(w, http.StatusInternalServerError, "gagal membaca baris audit")
			return
		}
		if len(beforeBytes) > 0 {
			rec.BeforeData = json.RawMessage(beforeBytes)
		}
		if len(afterBytes) > 0 {
			rec.AfterData = json.RawMessage(afterBytes)
		}
		rec.OccurredAt = occ.UTC().Format(time.RFC3339Nano)
		items = append(items, rec)
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) handleRejectMutation(w http.ResponseWriter, r *http.Request) {
	middleware.WriteError(w, http.StatusMethodNotAllowed, "audit trail bersifat append-only; perubahan dan penghapusan ditolak")
}

func main() {
	serviceName := getEnv("SERVICE_NAME", "audit-service")
	logger := observability.InitLogger(serviceName)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdownTracer, err := observability.InitTracer(ctx, serviceName)
	if err != nil {
		logger.Warn("tracer init gagal, lanjut tanpa exporter", "error", err)
	} else {
		defer func() { _ = shutdownTracer(context.Background()) }()
	}

	pool, err := db.Connect(ctx, os.Getenv("DB_DSN"), logger)
	if err != nil {
		logger.Error("koneksi audit_db gagal", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	nc, err := messaging.Connect(ctx, getEnv("NATS_URL", "nats://localhost:4222"), serviceName, logger)
	if err != nil {
		logger.Warn("koneksi NATS gagal saat startup, event audit tidak dipublikasikan", "error", err)
	} else {
		defer nc.Close()
	}

	srv := &Server{pool: pool, nats: nc, logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", srv.handleHealth)
	mux.HandleFunc("POST /audit", srv.handleCreateAudit)
	mux.HandleFunc("GET /audit", srv.handleListAudit)
	mux.HandleFunc("PUT /audit/{id}", srv.handleRejectMutation)
	mux.HandleFunc("PATCH /audit/{id}", srv.handleRejectMutation)
	mux.HandleFunc("DELETE /audit/{id}", srv.handleRejectMutation)

	handler := middleware.CORS(middleware.Timeout(8*time.Second, middleware.TraceAndLog(serviceName, logger, mux)))
	httpSrv := &http.Server{Addr: ":" + getEnv("PORT", "8005"), Handler: handler}

	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
	}()

	logger.Info("audit-service berjalan", "port", getEnv("PORT", "8005"))
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server berhenti dengan error", "error", err)
		os.Exit(1)
	}
}

func getEnv(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}

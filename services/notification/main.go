package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kelompok10/kantin-platform/shared/auditclient"
	"github.com/kelompok10/kantin-platform/shared/db"
	"github.com/kelompok10/kantin-platform/shared/messaging"
	"github.com/kelompok10/kantin-platform/shared/middleware"
	"github.com/kelompok10/kantin-platform/shared/observability"
)

type PaymentEventData struct {
	PaymentID   string  `json:"payment_id"`
	OrderID     string  `json:"order_id"`
	StudentID   string  `json:"student_id"`
	StudentName string  `json:"student_name"`
	ProductName string  `json:"product_name"`
	Qty         int     `json:"qty"`
	Amount      float64 `json:"amount"`
	Method      string  `json:"method"`
	Status      string  `json:"status"`
}

type Notification struct {
	ID          string `json:"id"`
	EventID     string `json:"event_id"`
	OrderID     string `json:"order_id"`
	StudentID   string `json:"student_id"`
	Channel     string `json:"channel"`
	Title       string `json:"title"`
	Message     string `json:"message"`
	Status      string `json:"status"`
	ErrorDetail string `json:"error_detail"`
	TraceID     string `json:"trace_id"`
	RequestID   string `json:"request_id"`
	CreatedAt   string `json:"created_at"`
}

type Server struct {
	pool   *pgxpool.Pool
	nats   *messaging.Client
	audit  *auditclient.Client
	logger *slog.Logger
}

func (s *Server) handlePaymentEvent(ctx context.Context, env messaging.Envelope) error {
	var data PaymentEventData
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx,
		`INSERT INTO processed_events (event_id, subject) VALUES ($1, $2) ON CONFLICT (event_id) DO NOTHING`,
		env.EventID, env.Subject,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		observability.LogWithTrace(ctx, s.logger, slog.LevelInfo, "event notifikasi duplikat dilewati", "event_id", env.EventID)
		return nil
	}

	title := "Pembayaran Berhasil"
	msg := fmt.Sprintf("Pesanan %dx %s sebesar Rp %.0f via %s telah dibayar.", data.Qty, data.ProductName, data.Amount, data.Method)
	status := "sent"
	errDetail := ""

	if env.Subject == "kantin.payment.failed" || data.Status == "failed" {
		title = "Pembayaran Gagal"
		msg = fmt.Sprintf("Pembayaran pesanan %dx %s via %s gagal diproses. Silakan coba lagi.", data.Qty, data.ProductName, data.Method)
	}
	// Simulasi kegagalan kirim opsional bila channel error diaktifkan
	if os.Getenv("SIMULATE_NOTIFY_FAILURE") == "true" {
		status = "failed"
		errDetail = "simulated notification gateway timeout"
	}

	notifID := uuid.NewString()
	_, err = tx.Exec(ctx,
		`INSERT INTO notifications
		(id, event_id, order_id, student_id, channel, title, message, status, error_detail, trace_id, request_id)
		VALUES ($1,$2,$3,$4,'in_app',$5,$6,$7,$8,$9,$10)
		ON CONFLICT (event_id) DO NOTHING`,
		notifID, env.EventID, data.OrderID, data.StudentID, title, msg, status, errDetail,
		observability.TraceIDFromContext(ctx), observability.RequestIDFromContext(ctx),
	)
	if err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	observability.LogWithTrace(ctx, s.logger, slog.LevelInfo, "notifikasi diproses",
		"notification_id", notifID, "student_id", data.StudentID, "order_id", data.OrderID, "status", status)

	s.audit.Emit(ctx, auditclient.Record{
		ActorID:    "notification-service",
		ActorRole:  "service",
		Action:     "notification." + status,
		EntityType: "notification",
		EntityID:   notifID,
		AfterData: map[string]any{
			"order_id":   data.OrderID,
			"student_id": data.StudentID,
			"title":      title,
			"status":     status,
		},
		Result: map[bool]string{true: "success", false: "failure"}[status == "sent"],
	})
	return nil
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.pool.Ping(ctx); err != nil {
		middleware.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "unhealthy", "service": "notification-service", "error": err.Error()})
		return
	}
	natsOK := s.nats != nil && s.nats.NC != nil && s.nats.NC.IsConnected()
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "notification-service", "nats_connected": natsOK})
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	studentID := q.Get("student_id")
	if r.Header.Get("X-Actor-Role") == "student" {
		if actor := r.Header.Get("X-Actor-ID"); actor != "" {
			studentID = actor
		}
	}
	limit := 30
	if l, err := strconv.Atoi(q.Get("limit")); err == nil && l > 0 && l <= 100 {
		limit = l
	}
	rows, err := s.pool.Query(r.Context(),
		`SELECT id::text, event_id::text, COALESCE(order_id::text,''), student_id, channel, title, message,
		        status, error_detail, trace_id, request_id, created_at
		 FROM notifications
		 WHERE ($1 = '' OR student_id = $1)
		 ORDER BY created_at DESC
		 LIMIT $2`,
		studentID, limit,
	)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal mengambil notifikasi")
		return
	}
	defer rows.Close()

	items := make([]Notification, 0)
	for rows.Next() {
		var n Notification
		var ts time.Time
		if err := rows.Scan(&n.ID, &n.EventID, &n.OrderID, &n.StudentID, &n.Channel, &n.Title, &n.Message,
			&n.Status, &n.ErrorDetail, &n.TraceID, &n.RequestID, &ts); err != nil {
			middleware.WriteError(w, http.StatusInternalServerError, "gagal membaca notifikasi")
			return
		}
		n.CreatedAt = ts.UTC().Format(time.RFC3339Nano)
		items = append(items, n)
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func main() {
	serviceName := getEnv("SERVICE_NAME", "notification-service")
	logger := observability.InitLogger(serviceName)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdownTracer, err := observability.InitTracer(ctx, serviceName)
	if err != nil {
		logger.Warn("tracer init gagal", "error", err)
	} else {
		defer func() { _ = shutdownTracer(context.Background()) }()
	}

	pool, err := db.Connect(ctx, os.Getenv("DB_DSN"), logger)
	if err != nil {
		logger.Error("koneksi notification_db gagal", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	nc, err := messaging.Connect(ctx, getEnv("NATS_URL", "nats://localhost:4222"), serviceName, logger)
	if err != nil {
		logger.Error("koneksi NATS gagal", "error", err)
		os.Exit(1)
	}
	defer nc.Close()

	audit := auditclient.New(os.Getenv("AUDIT_URL"), logger)
	srv := &Server{pool: pool, nats: nc, audit: audit, logger: logger}

	go nc.Consume(ctx, "kantin.payment.completed", "notification-payment-completed", srv.handlePaymentEvent)
	go nc.Consume(ctx, "kantin.payment.failed", "notification-payment-failed", srv.handlePaymentEvent)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", srv.handleHealth)
	mux.HandleFunc("GET /notifications", srv.handleList)

	handler := middleware.CORS(middleware.Timeout(8*time.Second, middleware.TraceAndLog(serviceName, logger, mux)))
	httpSrv := &http.Server{Addr: ":" + getEnv("PORT", "8004"), Handler: handler}

	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
	}()

	logger.Info("notification-service berjalan", "port", getEnv("PORT", "8004"))
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server berhenti", "error", err)
		os.Exit(1)
	}
}

func getEnv(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}

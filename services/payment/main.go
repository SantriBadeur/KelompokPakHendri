package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kelompok10/kantin-platform/shared/auditclient"
	"github.com/kelompok10/kantin-platform/shared/db"
	"github.com/kelompok10/kantin-platform/shared/messaging"
	"github.com/kelompok10/kantin-platform/shared/middleware"
	"github.com/kelompok10/kantin-platform/shared/observability"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
)

var validMethods = map[string]bool{"qris": true, "ewallet": true, "card": true}
var methodList = []string{"qris", "ewallet", "card"}

type OrderCreatedData struct {
	OrderID       string  `json:"order_id"`
	StudentID     string  `json:"student_id"`
	StudentName   string  `json:"student_name"`
	Faculty       string  `json:"faculty"`
	ProductID     string  `json:"product_id"`
	ProductName   string  `json:"product_name"`
	Category      string  `json:"category"`
	Qty           int     `json:"qty"`
	UnitPrice     float64 `json:"unit_price"`
	Amount        float64 `json:"amount"`
	PaymentMethod string  `json:"payment_method"`
	Status        string  `json:"status"`
}

type Payment struct {
	ID             string  `json:"id"`
	OrderID        string  `json:"order_id"`
	StudentID      string  `json:"student_id"`
	StudentName    string  `json:"student_name"`
	Faculty        string  `json:"faculty"`
	ProductID      string  `json:"product_id"`
	ProductName    string  `json:"product_name"`
	Category       string  `json:"category"`
	Qty            int     `json:"qty"`
	Amount         float64 `json:"amount"`
	Method         string  `json:"method"`
	Status         string  `json:"status"`
	FailureReason  string  `json:"failure_reason"`
	IdempotencyKey *string `json:"idempotency_key,omitempty"`
	TraceID        string  `json:"trace_id"`
	RequestID      string  `json:"request_id"`
	CreatedAt      string  `json:"created_at"`
}

type Server struct {
	pool     *pgxpool.Pool
	nats     *messaging.Client
	audit    *auditclient.Client
	failRate float64
	logger   *slog.Logger
}

func (s *Server) handleOrderCreated(ctx context.Context, env messaging.Envelope) error {
	var data OrderCreatedData
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return err
	}

	method := data.PaymentMethod
	if !validMethods[method] {
		method = methodList[rand.IntN(len(methodList))]
	}
	status := "completed"
	failureReason := ""
	if rand.Float64() < s.failRate {
		status = "failed"
		failureReason = "Simulasi saldo tidak cukup / timeout issuer"
	}

	_, err := s.processPayment(ctx, env.EventID, data.OrderID, data, method, status, failureReason, "order:"+data.OrderID)
	return err
}

func (s *Server) processPayment(
	ctx context.Context,
	sourceEventID, orderID string,
	data OrderCreatedData,
	method, status, failureReason, idemKey string,
) (*Payment, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if sourceEventID != "" {
		evTag, err := tx.Exec(ctx,
			`INSERT INTO processed_events (event_id, subject) VALUES ($1, 'kantin.order.created') ON CONFLICT (event_id) DO NOTHING`,
			sourceEventID,
		)
		if err != nil {
			return nil, err
		}
		if evTag.RowsAffected() == 0 {
			observability.LogWithTrace(ctx, s.logger, slog.LevelInfo, "event payment duplikat dilewati", "event_id", sourceEventID)
			existing, _ := s.getByOrderTx(ctx, tx, orderID)
			return existing, nil
		}
	}

	if idemKey != "" {
		if existing, err := s.getByIdempotencyTx(ctx, tx, idemKey); err == nil && existing != nil {
			return existing, nil
		}
	}

	paymentID := uuid.NewString()
	outEventID := uuid.NewString()
	now := time.Now().UTC()

	var idemArg any
	if idemKey != "" {
		idemArg = idemKey
	}

	tag, err := tx.Exec(ctx,
		`INSERT INTO payments
		(id, order_id, student_id, student_name, faculty, product_id, product_name, category, qty, amount, method, status, failure_reason, idempotency_key, event_id, trace_id, request_id, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)
		ON CONFLICT (order_id) DO NOTHING`,
		paymentID, orderID, data.StudentID, data.StudentName, data.Faculty,
		data.ProductID, data.ProductName, data.Category, data.Qty, data.Amount,
		method, status, failureReason, idemArg, outEventID,
		observability.TraceIDFromContext(ctx), observability.RequestIDFromContext(ctx), now,
	)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		observability.LogWithTrace(ctx, s.logger, slog.LevelInfo, "payment untuk order sudah ada, dilewati", "order_id", orderID)
		existing, _ := s.getByOrderTx(ctx, tx, orderID)
		_ = tx.Commit(ctx)
		return existing, nil
	}

	subject := "kantin.payment.completed"
	if status == "failed" {
		subject = "kantin.payment.failed"
	}

	payload := map[string]any{
		"payment_id":   paymentID,
		"order_id":     orderID,
		"student_id":   data.StudentID,
		"student_name": data.StudentName,
		"faculty":      data.Faculty,
		"product_id":   data.ProductID,
		"product_name": data.ProductName,
		"category":     data.Category,
		"qty":          data.Qty,
		"amount":       data.Amount,
		"method":       method,
		"status":       status,
		"created_at":   now.Format(time.RFC3339Nano),
	}
	if err := s.enqueueOutbox(ctx, tx, outEventID, subject, payload); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	go s.flushOutbox(context.Background())

	s.audit.Emit(ctx, auditclient.Record{
		ActorID:    "payment-service",
		ActorRole:  "service",
		Action:     "payment." + status,
		EntityType: "payment",
		EntityID:   paymentID,
		BeforeData: map[string]any{"order_id": orderID, "status": "pending"},
		AfterData:  map[string]any{"order_id": orderID, "method": method, "amount": data.Amount, "status": status},
		Result:     map[bool]string{true: "success", false: "failure"}[status == "completed"],
	})

	return &Payment{
		ID:            paymentID,
		OrderID:       orderID,
		StudentID:     data.StudentID,
		StudentName:   data.StudentName,
		Faculty:       data.Faculty,
		ProductID:     data.ProductID,
		ProductName:   data.ProductName,
		Category:      data.Category,
		Qty:           data.Qty,
		Amount:        data.Amount,
		Method:        method,
		Status:        status,
		FailureReason: failureReason,
		TraceID:       observability.TraceIDFromContext(ctx),
		RequestID:     observability.RequestIDFromContext(ctx),
		CreatedAt:     now.Format(time.RFC3339Nano),
	}, nil
}

func (s *Server) getByOrderTx(ctx context.Context, tx pgx.Tx, orderID string) (*Payment, error) {
	var p Payment
	var ts time.Time
	err := tx.QueryRow(ctx,
		`SELECT id::text, order_id::text, student_id, student_name, faculty, product_id, product_name, category,
		        qty, amount::float8, method, status, failure_reason, trace_id, request_id, created_at
		 FROM payments WHERE order_id = $1`, orderID,
	).Scan(&p.ID, &p.OrderID, &p.StudentID, &p.StudentName, &p.Faculty, &p.ProductID, &p.ProductName, &p.Category,
		&p.Qty, &p.Amount, &p.Method, &p.Status, &p.FailureReason, &p.TraceID, &p.RequestID, &ts)
	if err != nil {
		return nil, err
	}
	p.CreatedAt = ts.UTC().Format(time.RFC3339Nano)
	return &p, nil
}

func (s *Server) getByIdempotencyTx(ctx context.Context, tx pgx.Tx, idemKey string) (*Payment, error) {
	var p Payment
	var ts time.Time
	err := tx.QueryRow(ctx,
		`SELECT id::text, order_id::text, student_id, student_name, faculty, product_id, product_name, category,
		        qty, amount::float8, method, status, failure_reason, trace_id, request_id, created_at
		 FROM payments WHERE idempotency_key = $1`, idemKey,
	).Scan(&p.ID, &p.OrderID, &p.StudentID, &p.StudentName, &p.Faculty, &p.ProductID, &p.ProductName, &p.Category,
		&p.Qty, &p.Amount, &p.Method, &p.Status, &p.FailureReason, &p.TraceID, &p.RequestID, &ts)
	if err != nil {
		return nil, err
	}
	p.CreatedAt = ts.UTC().Format(time.RFC3339Nano)
	return &p, nil
}

func (s *Server) enqueueOutbox(ctx context.Context, tx pgx.Tx, eventID, subject string, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	env := messaging.Envelope{
		EventID:    eventID,
		Subject:    subject,
		OccurredAt: time.Now().UTC().Format(time.RFC3339Nano),
		Producer:   "payment-service",
		TraceID:    observability.TraceIDFromContext(ctx),
		RequestID:  observability.RequestIDFromContext(ctx),
		Data:       raw,
	}
	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	if rid := observability.RequestIDFromContext(ctx); rid != "" {
		carrier["X-Request-ID"] = rid
	}
	envJSON, _ := json.Marshal(env)
	hdrJSON, _ := json.Marshal(carrier)
	_, err = tx.Exec(ctx,
		`INSERT INTO outbox_events (id, subject, payload, headers) VALUES ($1,$2,$3::jsonb,$4::jsonb)`,
		eventID, subject, string(envJSON), string(hdrJSON),
	)
	return err
}

func (s *Server) flushOutbox(ctx context.Context) {
	rows, err := s.pool.Query(ctx,
		`SELECT id::text, payload, headers FROM outbox_events WHERE published_at IS NULL ORDER BY created_at ASC LIMIT 25`,
	)
	if err != nil {
		return
	}
	defer rows.Close()

	type rowItem struct {
		id      string
		payload []byte
		headers []byte
	}
	var pending []rowItem
	for rows.Next() {
		var item rowItem
		if err := rows.Scan(&item.id, &item.payload, &item.headers); err == nil {
			pending = append(pending, item)
		}
	}

	for _, item := range pending {
		var env messaging.Envelope
		if err := json.Unmarshal(item.payload, &env); err != nil {
			continue
		}
		carrier := propagation.MapCarrier{}
		_ = json.Unmarshal(item.headers, &carrier)
		pubCtx := otel.GetTextMapPropagator().Extract(ctx, carrier)
		if rid := carrier["X-Request-ID"]; rid != "" {
			pubCtx = observability.WithRequestID(pubCtx, rid)
		}
		if err := s.nats.PublishEnvelope(pubCtx, env); err != nil {
			_, _ = s.pool.Exec(ctx, `UPDATE outbox_events SET attempts = attempts + 1, last_error = $2 WHERE id = $1`, item.id, err.Error())
			continue
		}
		_, _ = s.pool.Exec(ctx, `UPDATE outbox_events SET published_at = now() WHERE id = $1`, item.id)
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.pool.Ping(ctx); err != nil {
		middleware.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "unhealthy", "service": "payment-service", "error": err.Error()})
		return
	}
	natsOK := s.nats != nil && s.nats.NC != nil && s.nats.NC.IsConnected()
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "payment-service", "nats_connected": natsOK})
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
		`SELECT id::text, order_id::text, student_id, student_name, faculty, product_id, product_name, category,
		        qty, amount::float8, method, status, failure_reason, trace_id, request_id, created_at
		 FROM payments
		 WHERE ($1 = '' OR student_id = $1)
		 ORDER BY created_at DESC LIMIT $2`,
		studentID, limit,
	)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal mengambil riwayat pembayaran")
		return
	}
	defer rows.Close()

	items := make([]Payment, 0)
	for rows.Next() {
		var p Payment
		var ts time.Time
		if err := rows.Scan(&p.ID, &p.OrderID, &p.StudentID, &p.StudentName, &p.Faculty, &p.ProductID, &p.ProductName,
			&p.Category, &p.Qty, &p.Amount, &p.Method, &p.Status, &p.FailureReason, &p.TraceID, &p.RequestID, &ts); err == nil {
			p.CreatedAt = ts.UTC().Format(time.RFC3339Nano)
			items = append(items, p)
		}
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) handleGetByOrder(w http.ResponseWriter, r *http.Request) {
	orderID := r.PathValue("orderId")
	var p Payment
	var ts time.Time
	err := s.pool.QueryRow(r.Context(),
		`SELECT id::text, order_id::text, student_id, student_name, faculty, product_id, product_name, category,
		        qty, amount::float8, method, status, failure_reason, trace_id, request_id, created_at
		 FROM payments WHERE order_id = $1`, orderID,
	).Scan(&p.ID, &p.OrderID, &p.StudentID, &p.StudentName, &p.Faculty, &p.ProductID, &p.ProductName, &p.Category,
		&p.Qty, &p.Amount, &p.Method, &p.Status, &p.FailureReason, &p.TraceID, &p.RequestID, &ts)
	if errors.Is(err, pgx.ErrNoRows) {
		middleware.WriteError(w, http.StatusNotFound, "pembayaran belum ditemukan")
		return
	}
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal membaca pembayaran")
		return
	}
	p.CreatedAt = ts.UTC().Format(time.RFC3339Nano)
	middleware.WriteJSON(w, http.StatusOK, p)
}

func (s *Server) handleCreatePayment(w http.ResponseWriter, r *http.Request) {
	var req OrderCreatedData
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.OrderID == "" || req.Amount <= 0 {
		middleware.WriteError(w, http.StatusBadRequest, "payload pembayaran tidak valid")
		return
	}
	method := req.PaymentMethod
	if !validMethods[method] {
		method = "qris"
	}
	idemKey := r.Header.Get("Idempotency-Key")
	if idemKey == "" {
		idemKey = "http:" + req.OrderID
	}
	status := "completed"
	failureReason := ""
	if rand.Float64() < s.failRate {
		status = "failed"
		failureReason = "Simulasi pembayaran ditolak oleh penyedia"
	}
	p, err := s.processPayment(r.Context(), "", req.OrderID, req, method, status, failureReason, idemKey)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal memproses pembayaran")
		return
	}
	middleware.WriteJSON(w, http.StatusOK, p)
}

func main() {
	serviceName := getEnv("SERVICE_NAME", "payment-service")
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
		logger.Error("koneksi payment_db gagal", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	nc, err := messaging.Connect(ctx, getEnv("NATS_URL", "nats://localhost:4222"), serviceName, logger)
	if err != nil {
		logger.Error("koneksi NATS gagal", "error", err)
		os.Exit(1)
	}
	defer nc.Close()

	failRate := 0.12
	if raw := os.Getenv("PAYMENT_FAIL_RATE"); raw != "" {
		if f, err := strconv.ParseFloat(raw, 64); err == nil && f >= 0 && f <= 1 {
			failRate = f
		}
	}

	audit := auditclient.New(os.Getenv("AUDIT_URL"), logger)
	srv := &Server{pool: pool, nats: nc, audit: audit, failRate: failRate, logger: logger}

	go nc.Consume(ctx, "kantin.order.created", "payment-svc", srv.handleOrderCreated)
	go func() {
		tk := time.NewTicker(2 * time.Second)
		defer tk.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tk.C:
				srv.flushOutbox(ctx)
			}
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", srv.handleHealth)
	mux.HandleFunc("GET /payments", srv.handleList)
	mux.HandleFunc("GET /payments/order/{orderId}", srv.handleGetByOrder)
	mux.HandleFunc("POST /payments", srv.handleCreatePayment)

	handler := middleware.CORS(middleware.Timeout(8*time.Second, middleware.TraceAndLog(serviceName, logger, mux)))
	httpSrv := &http.Server{Addr: ":" + getEnv("PORT", "8002"), Handler: handler}

	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
	}()

	logger.Info("payment-service berjalan", "port", getEnv("PORT", "8002"), "fail_rate", failRate)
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

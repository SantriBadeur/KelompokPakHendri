package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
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

type PaymentCompletedData struct {
	PaymentID   string `json:"payment_id"`
	OrderID     string `json:"order_id"`
	ProductID   string `json:"product_id"`
	ProductName string `json:"product_name"`
	Category    string `json:"category"`
	Qty         int    `json:"qty"`
}

type StockItem struct {
	ProductID   string `json:"product_id"`
	ProductName string `json:"product_name"`
	Category    string `json:"category"`
	Stock       int    `json:"stock"`
	UpdatedAt   string `json:"updated_at"`
}

type Movement struct {
	ID          string  `json:"id"`
	OrderID     *string `json:"order_id"`
	ProductID   string  `json:"product_id"`
	ProductName string  `json:"product_name"`
	Category    string  `json:"category"`
	Delta       int     `json:"delta"`
	StockAfter  int     `json:"stock_after"`
	Reason      string  `json:"reason"`
	CreatedAt   string  `json:"created_at"`
}

type Server struct {
	pool   *pgxpool.Pool
	nats   *messaging.Client
	audit  *auditclient.Client
	logger *slog.Logger
}

func (s *Server) handlePaymentCompleted(ctx context.Context, env messaging.Envelope) error {
	var data PaymentCompletedData
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	evTag, err := tx.Exec(ctx,
		`INSERT INTO processed_events (event_id, subject) VALUES ($1,$2) ON CONFLICT (event_id) DO NOTHING`,
		env.EventID, env.Subject,
	)
	if err != nil {
		return err
	}
	if evTag.RowsAffected() == 0 {
		observability.LogWithTrace(ctx, s.logger, slog.LevelInfo, "event inventory duplikat dilewati", "event_id", env.EventID)
		return nil
	}

	var stockBefore int
	err = tx.QueryRow(ctx, `SELECT stock FROM stock_items WHERE product_id = $1 FOR UPDATE`, data.ProductID).Scan(&stockBefore)
	if errors.Is(err, pgx.ErrNoRows) {
		stockBefore = 0
		_, err = tx.Exec(ctx,
			`INSERT INTO stock_items (product_id, product_name, category, stock) VALUES ($1,$2,$3,0)`,
			data.ProductID, data.ProductName, data.Category,
		)
	}
	if err != nil {
		return err
	}

	stockAfter := stockBefore - data.Qty
	if stockAfter < 0 {
		stockAfter = 0
	}

	movementID := uuid.NewString()
	now := time.Now().UTC()
	outEventID := uuid.NewString()

	movTag, err := tx.Exec(ctx,
		`INSERT INTO inventory_movements
		(id, order_id, product_id, product_name, category, delta, stock_after, reason, event_id, trace_id, request_id, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,'sale',$8,$9,$10,$11)
		ON CONFLICT (order_id) DO NOTHING`,
		movementID, data.OrderID, data.ProductID, data.ProductName, data.Category,
		-data.Qty, stockAfter, outEventID,
		observability.TraceIDFromContext(ctx), observability.RequestIDFromContext(ctx), now,
	)
	if err != nil {
		return err
	}
	if movTag.RowsAffected() == 0 {
		observability.LogWithTrace(ctx, s.logger, slog.LevelInfo, "pergerakan stok untuk order sudah tercatat, dilewati", "order_id", data.OrderID)
		return tx.Commit(ctx)
	}

	_, err = tx.Exec(ctx,
		`UPDATE stock_items SET stock = $2, updated_at = $3 WHERE product_id = $1`,
		data.ProductID, stockAfter, now,
	)
	if err != nil {
		return err
	}

	payload := map[string]any{
		"movement_id":  movementID,
		"order_id":     data.OrderID,
		"product_id":   data.ProductID,
		"product_name": data.ProductName,
		"category":     data.Category,
		"delta":        -data.Qty,
		"stock_after":  stockAfter,
		"reason":       "sale",
		"created_at":   now.Format(time.RFC3339Nano),
	}
	if err := s.enqueueOutbox(ctx, tx, outEventID, "kantin.inventory.updated", payload); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	go s.flushOutbox(context.Background())

	s.audit.Emit(ctx, auditclient.Record{
		ActorID:    "inventory-service",
		ActorRole:  "service",
		Action:     "inventory.updated",
		EntityType: "product",
		EntityID:   data.ProductID,
		BeforeData: map[string]any{"stock": stockBefore},
		AfterData:  map[string]any{"stock": stockAfter, "delta": -data.Qty, "order_id": data.OrderID},
		Result:     "success",
	})
	return nil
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
		Producer:   "inventory-service",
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
		middleware.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "unhealthy", "service": "inventory-service", "error": err.Error()})
		return
	}
	natsOK := s.nats != nil && s.nats.NC != nil && s.nats.NC.IsConnected()
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "inventory-service", "nats_connected": natsOK})
}

func (s *Server) handleGetInventory(w http.ResponseWriter, r *http.Request) {
	rows, err := s.pool.Query(r.Context(),
		`SELECT product_id, product_name, category, stock, updated_at FROM stock_items ORDER BY product_id`,
	)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal mengambil stok")
		return
	}
	defer rows.Close()

	items := make([]StockItem, 0)
	for rows.Next() {
		var it StockItem
		var ts time.Time
		if err := rows.Scan(&it.ProductID, &it.ProductName, &it.Category, &it.Stock, &ts); err == nil {
			it.UpdatedAt = ts.UTC().Format(time.RFC3339Nano)
			items = append(items, it)
		}
	}

	mrows, err := s.pool.Query(r.Context(),
		`SELECT id::text, order_id::text, product_id, product_name, category, delta, stock_after, reason, created_at
		 FROM inventory_movements ORDER BY created_at DESC LIMIT 30`,
	)
	movements := make([]Movement, 0)
	if err == nil {
		defer mrows.Close()
		for mrows.Next() {
			var mv Movement
			var ts time.Time
			if err := mrows.Scan(&mv.ID, &mv.OrderID, &mv.ProductID, &mv.ProductName, &mv.Category,
				&mv.Delta, &mv.StockAfter, &mv.Reason, &ts); err == nil {
				mv.CreatedAt = ts.UTC().Format(time.RFC3339Nano)
				movements = append(movements, mv)
			}
		}
	}

	middleware.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "movements": movements})
}

func (s *Server) handleAdjustStock(w http.ResponseWriter, r *http.Request) {
	productID := r.PathValue("productId")
	var req struct {
		Delta  int    `json:"delta"`
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Delta == 0 {
		middleware.WriteError(w, http.StatusBadRequest, "delta stok tidak valid (tidak boleh 0)")
		return
	}
	if req.Reason == "" {
		req.Reason = "restock"
	}

	tx, err := s.pool.Begin(r.Context())
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "transaksi gagal")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	var stockBefore int
	var name, cat string
	err = tx.QueryRow(r.Context(), `SELECT product_name, category, stock FROM stock_items WHERE product_id = $1 FOR UPDATE`, productID).
		Scan(&name, &cat, &stockBefore)
	if errors.Is(err, pgx.ErrNoRows) {
		middleware.WriteError(w, http.StatusNotFound, "produk tidak ditemukan di inventaris")
		return
	}
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal membaca stok")
		return
	}

	stockAfter := stockBefore + req.Delta
	if stockAfter < 0 {
		middleware.WriteError(w, http.StatusConflict, "stok tidak boleh negatif")
		return
	}

	now := time.Now().UTC()
	movementID := uuid.NewString()
	eventID := uuid.NewString()

	_, err = tx.Exec(r.Context(), `UPDATE stock_items SET stock = $2, updated_at = $3 WHERE product_id = $1`, productID, stockAfter, now)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal update stok")
		return
	}
	_, err = tx.Exec(r.Context(),
		`INSERT INTO inventory_movements (id, order_id, product_id, product_name, category, delta, stock_after, reason, event_id, trace_id, request_id, created_at)
		 VALUES ($1, NULL, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		movementID, productID, name, cat, req.Delta, stockAfter, req.Reason, eventID,
		observability.TraceIDFromContext(r.Context()), observability.RequestIDFromContext(r.Context()), now,
	)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal menyimpan riwayat stok")
		return
	}

	// Gunakan subject kantin.inventory.adjusted untuk penyesuaian non-order agar referential_integrity Silver/DQ tetap terjaga
	payload := map[string]any{
		"movement_id":  movementID,
		"product_id":   productID,
		"product_name": name,
		"category":     cat,
		"delta":        req.Delta,
		"stock_after":  stockAfter,
		"reason":       req.Reason,
		"created_at":   now.Format(time.RFC3339Nano),
	}
	if err := s.enqueueOutbox(r.Context(), tx, eventID, "kantin.inventory.adjusted", payload); err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal mencatat outbox")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "commit gagal")
		return
	}

	go s.flushOutbox(context.Background())

	actorID := r.Header.Get("X-Actor-ID")
	if actorID == "" {
		actorID = "admin"
	}
	actorRole := r.Header.Get("X-Actor-Role")
	if actorRole == "" {
		actorRole = "admin"
	}
	s.audit.Emit(r.Context(), auditclient.Record{
		ActorID:    actorID,
		ActorRole:  actorRole,
		Action:     "inventory.adjusted",
		EntityType: "product",
		EntityID:   productID,
		BeforeData: map[string]any{"stock": stockBefore},
		AfterData:  map[string]any{"stock": stockAfter, "delta": req.Delta, "reason": req.Reason},
		SourceIP:   r.Header.Get("X-Source-IP"),
		Result:     "success",
	})

	middleware.WriteJSON(w, http.StatusOK, map[string]any{"product_id": productID, "stock_before": stockBefore, "stock_after": stockAfter, "delta": req.Delta})
}

func (s *Server) handleUpsertItem(w http.ResponseWriter, r *http.Request) {
	var req StockItem
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ProductID == "" {
		middleware.WriteError(w, http.StatusBadRequest, "data produk tidak valid")
		return
	}
	_, err := s.pool.Exec(r.Context(),
		`INSERT INTO stock_items (product_id, product_name, category, stock)
		 VALUES ($1,$2,$3,$4)
		 ON CONFLICT (product_id) DO UPDATE SET product_name = EXCLUDED.product_name, category = EXCLUDED.category, stock = EXCLUDED.stock, updated_at = now()`,
		req.ProductID, req.ProductName, req.Category, req.Stock,
	)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal sinkronisasi stok produk")
		return
	}
	middleware.WriteJSON(w, http.StatusOK, req)
}

func main() {
	serviceName := getEnv("SERVICE_NAME", "inventory-service")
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
		logger.Error("koneksi inventory_db gagal", "error", err)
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

	go nc.Consume(ctx, "kantin.payment.completed", "inventory-svc", srv.handlePaymentCompleted)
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
	mux.HandleFunc("GET /inventory", srv.handleGetInventory)
	mux.HandleFunc("POST /inventory/{productId}/adjust", srv.handleAdjustStock)
	mux.HandleFunc("POST /inventory/items", srv.handleUpsertItem)

	handler := middleware.CORS(middleware.Timeout(8*time.Second, middleware.TraceAndLog(serviceName, logger, mux)))
	httpSrv := &http.Server{Addr: ":" + getEnv("PORT", "8003"), Handler: handler}

	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
	}()

	logger.Info("inventory-service berjalan", "port", getEnv("PORT", "8003"))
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

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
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
	"golang.org/x/crypto/bcrypt"
)

type User struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	Role    string `json:"role"`
	Faculty string `json:"faculty"`
}

type Product struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Category    string  `json:"category"`
	Price       float64 `json:"price"`
	Stock       int     `json:"stock"`
	ImageURL    string  `json:"image_url"`
	IsActive    bool    `json:"is_active"`
	UpdatedAt   string  `json:"updated_at"`
}

type Order struct {
	ID            string  `json:"id"`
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
	PaymentStatus string  `json:"payment_status"`
	TraceID       string  `json:"trace_id"`
	RequestID     string  `json:"request_id"`
	CreatedAt     string  `json:"created_at"`
	UpdatedAt     string  `json:"updated_at"`
}

type Server struct {
	pool         *pgxpool.Pool
	nats         *messaging.Client
	audit        *auditclient.Client
	inventoryURL string
	httpClient   *http.Client
	logger       *slog.Logger
}

func (s *Server) seedPasswords(ctx context.Context) error {
	stuHash, err := bcrypt.GenerateFromPassword([]byte("mahasiswa123"), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	admHash, err := bcrypt.GenerateFromPassword([]byte("admin123"), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if _, err := s.pool.Exec(ctx, `UPDATE users SET password_hash = $1 WHERE role = 'student' AND password_hash = ''`, string(stuHash)); err != nil {
		return err
	}
	if _, err := s.pool.Exec(ctx, `UPDATE users SET password_hash = $1 WHERE role = 'admin' AND password_hash = ''`, string(admHash)); err != nil {
		return err
	}
	return nil
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Identifier string `json:"identifier"`
		Email      string `json:"email"`
		Password   string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "permintaan login tidak valid")
		return
	}
	idOrEmail := strings.TrimSpace(req.Identifier)
	if idOrEmail == "" {
		idOrEmail = strings.TrimSpace(req.Email)
	}
	if idOrEmail == "" || req.Password == "" {
		middleware.WriteError(w, http.StatusBadRequest, "email/NIM dan password wajib diisi")
		return
	}

	var u User
	var hash string
	err := s.pool.QueryRow(r.Context(),
		`SELECT id, name, email, role, faculty, password_hash FROM users WHERE lower(email) = lower($1) OR upper(id) = upper($1)`,
		idOrEmail,
	).Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.Faculty, &hash)
	if errors.Is(err, pgx.ErrNoRows) || bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) != nil {
		s.audit.Emit(r.Context(), auditclient.Record{
			ActorID:    idOrEmail,
			ActorRole:  "anonymous",
			Action:     "user.login",
			EntityType: "user",
			EntityID:   idOrEmail,
			SourceIP:   middleware.ClientIP(r),
			Result:     "denied",
		})
		middleware.WriteError(w, http.StatusUnauthorized, "kredensial tidak sesuai")
		return
	}
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal verifikasi pengguna")
		return
	}

	token, err := middleware.SignToken(u.ID, u.Name, u.Email, u.Role, u.Faculty)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal menerbitkan token")
		return
	}

	s.audit.Emit(r.Context(), auditclient.Record{
		ActorID:    u.ID,
		ActorRole:  u.Role,
		Action:     "user.login",
		EntityType: "user",
		EntityID:   u.ID,
		AfterData:  map[string]any{"email": u.Email, "role": u.Role},
		SourceIP:   middleware.ClientIP(r),
		Result:     "success",
	})

	middleware.WriteJSON(w, http.StatusOK, map[string]any{"token": token, "user": u})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	actorID := r.Header.Get("X-Actor-ID")
	actorRole := r.Header.Get("X-Actor-Role")
	if actorID == "" {
		actorID = "anonymous"
		actorRole = "anonymous"
	}
	s.audit.Emit(r.Context(), auditclient.Record{
		ActorID:    actorID,
		ActorRole:  actorRole,
		Action:     "user.logout",
		EntityType: "user",
		EntityID:   actorID,
		SourceIP:   middleware.ClientIP(r),
		Result:     "success",
	})
	middleware.WriteJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}

func (s *Server) handleListProducts(w http.ResponseWriter, r *http.Request) {
	rows, err := s.pool.Query(r.Context(),
		`SELECT id, name, description, category, price::float8, stock, image_url, is_active, updated_at
		 FROM products WHERE is_active = true ORDER BY category, name`,
	)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal memuat katalog")
		return
	}
	defer rows.Close()

	items := make([]Product, 0)
	for rows.Next() {
		var p Product
		var ts time.Time
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.Category, &p.Price, &p.Stock, &p.ImageURL, &p.IsActive, &ts); err == nil {
			p.UpdatedAt = ts.UTC().Format(time.RFC3339Nano)
			items = append(items, p)
		}
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) handleGetProduct(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var p Product
	var ts time.Time
	err := s.pool.QueryRow(r.Context(),
		`SELECT id, name, description, category, price::float8, stock, image_url, is_active, updated_at FROM products WHERE id = $1`, id,
	).Scan(&p.ID, &p.Name, &p.Description, &p.Category, &p.Price, &p.Stock, &p.ImageURL, &p.IsActive, &ts)
	if errors.Is(err, pgx.ErrNoRows) {
		middleware.WriteError(w, http.StatusNotFound, "produk tidak ditemukan")
		return
	}
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal mengambil produk")
		return
	}
	p.UpdatedAt = ts.UTC().Format(time.RFC3339Nano)
	middleware.WriteJSON(w, http.StatusOK, p)
}

func (s *Server) handleCreateProduct(w http.ResponseWriter, r *http.Request) {
	var p Product
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "payload produk tidak valid")
		return
	}
	if p.ID == "" {
		p.ID = fmt.Sprintf("PRD-%03d", time.Now().Unix()%1000)
	}
	p.ID = strings.ToUpper(strings.TrimSpace(p.ID))
	p.Category = strings.ToLower(strings.TrimSpace(p.Category))
	if p.Name == "" || p.Price <= 0 || (p.Category != "makanan" && p.Category != "minuman" && p.Category != "snack") {
		middleware.WriteError(w, http.StatusBadRequest, "nama, kategori (makanan/minuman/snack), dan harga > 0 wajib diisi")
		return
	}
	p.IsActive = true
	now := time.Now().UTC()

	_, err := s.pool.Exec(r.Context(),
		`INSERT INTO products (id, name, description, category, price, stock, image_url, is_active, updated_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		p.ID, p.Name, p.Description, p.Category, p.Price, p.Stock, p.ImageURL, p.IsActive, now,
	)
	if err != nil {
		middleware.WriteError(w, http.StatusConflict, "produk gagal dibuat (ID mungkin sudah ada)")
		return
	}
	p.UpdatedAt = now.Format(time.RFC3339Nano)
	s.syncProductToInventory(r.Context(), p)

	s.audit.Emit(r.Context(), auditclient.Record{
		ActorID:    actorOr(r, "admin"),
		ActorRole:  roleOr(r, "admin"),
		Action:     "catalog.created",
		EntityType: "product",
		EntityID:   p.ID,
		AfterData:  p,
		SourceIP:   r.Header.Get("X-Source-IP"),
		Result:     "success",
	})
	middleware.WriteJSON(w, http.StatusCreated, p)
}

func (s *Server) handleUpdateProduct(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Name        *string  `json:"name"`
		Description *string  `json:"description"`
		Category    *string  `json:"category"`
		Price       *float64 `json:"price"`
		Stock       *int     `json:"stock"`
		IsActive    *bool    `json:"is_active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "payload update tidak valid")
		return
	}

	var before Product
	var ts time.Time
	err := s.pool.QueryRow(r.Context(),
		`SELECT id, name, description, category, price::float8, stock, image_url, is_active, updated_at FROM products WHERE id = $1`, id,
	).Scan(&before.ID, &before.Name, &before.Description, &before.Category, &before.Price, &before.Stock, &before.ImageURL, &before.IsActive, &ts)
	if errors.Is(err, pgx.ErrNoRows) {
		middleware.WriteError(w, http.StatusNotFound, "produk tidak ditemukan")
		return
	}
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal mengambil produk")
		return
	}
	before.UpdatedAt = ts.UTC().Format(time.RFC3339Nano)

	after := before
	if req.Name != nil {
		after.Name = *req.Name
	}
	if req.Description != nil {
		after.Description = *req.Description
	}
	if req.Category != nil {
		after.Category = strings.ToLower(*req.Category)
	}
	if req.Price != nil && *req.Price > 0 {
		after.Price = *req.Price
	}
	if req.Stock != nil && *req.Stock >= 0 {
		after.Stock = *req.Stock
	}
	if req.IsActive != nil {
		after.IsActive = *req.IsActive
	}
	now := time.Now().UTC()
	_, err = s.pool.Exec(r.Context(),
		`UPDATE products SET name=$2, description=$3, category=$4, price=$5, stock=$6, is_active=$7, updated_at=$8 WHERE id=$1`,
		id, after.Name, after.Description, after.Category, after.Price, after.Stock, after.IsActive, now,
	)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal memperbarui produk")
		return
	}
	after.UpdatedAt = now.Format(time.RFC3339Nano)
	s.syncProductToInventory(r.Context(), after)

	s.audit.Emit(r.Context(), auditclient.Record{
		ActorID:    actorOr(r, "admin"),
		ActorRole:  roleOr(r, "admin"),
		Action:     "catalog.updated",
		EntityType: "product",
		EntityID:   id,
		BeforeData: before,
		AfterData:  after,
		SourceIP:   r.Header.Get("X-Source-IP"),
		Result:     "success",
	})
	middleware.WriteJSON(w, http.StatusOK, after)
}

func (s *Server) syncProductToInventory(ctx context.Context, p Product) {
	if s.inventoryURL == "" {
		return
	}
	body, _ := json.Marshal(map[string]any{
		"product_id":   p.ID,
		"product_name": p.Name,
		"category":     p.Category,
		"stock":        p.Stock,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.inventoryURL+"/inventory/items", bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	middleware.InjectOutbound(ctx, req)
	resp, err := s.httpClient.Do(req)
	if err == nil {
		_ = resp.Body.Close()
	}
}

func (s *Server) handleCreateOrder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		StudentID     string `json:"student_id"`
		ProductID     string `json:"product_id"`
		Qty           int    `json:"qty"`
		PaymentMethod string `json:"payment_method"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "payload pesanan tidak valid")
		return
	}
	if actor := r.Header.Get("X-Actor-ID"); actor != "" && req.StudentID == "" {
		req.StudentID = actor
	}
	if req.Qty < 1 || req.Qty > 20 {
		middleware.WriteError(w, http.StatusBadRequest, "jumlah pesanan harus antara 1 sampai 20")
		return
	}
	if req.PaymentMethod == "" {
		req.PaymentMethod = "qris"
	}
	if req.PaymentMethod != "qris" && req.PaymentMethod != "ewallet" && req.PaymentMethod != "card" {
		middleware.WriteError(w, http.StatusBadRequest, "metode pembayaran harus qris, ewallet, atau card")
		return
	}

	idemKey := r.Header.Get("Idempotency-Key")
	if idemKey != "" {
		if existing, err := s.findOrderByIdempotency(r.Context(), idemKey); err == nil && existing != nil {
			middleware.WriteJSON(w, http.StatusOK, existing)
			return
		}
	}

	tx, err := s.pool.Begin(r.Context())
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal memulai transaksi")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	var studentName, faculty string
	err = tx.QueryRow(r.Context(), `SELECT name, faculty FROM users WHERE id = $1`, req.StudentID).Scan(&studentName, &faculty)
	if errors.Is(err, pgx.ErrNoRows) {
		middleware.WriteError(w, http.StatusNotFound, "mahasiswa tidak ditemukan")
		return
	}
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal membaca data mahasiswa")
		return
	}

	var prodName, category string
	var unitPrice float64
	var stock int
	err = tx.QueryRow(r.Context(),
		`SELECT name, category, price::float8, stock FROM products WHERE id = $1 AND is_active = true FOR UPDATE`,
		req.ProductID,
	).Scan(&prodName, &category, &unitPrice, &stock)
	if errors.Is(err, pgx.ErrNoRows) {
		middleware.WriteError(w, http.StatusNotFound, "produk tidak ditemukan")
		return
	}
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal membaca data produk")
		return
	}
	if stock < req.Qty {
		middleware.WriteError(w, http.StatusConflict, fmt.Sprintf("stok tidak mencukupi (tersisa %d)", stock))
		return
	}

	orderID := uuid.NewString()
	eventID := uuid.NewString()
	amount := unitPrice * float64(req.Qty)
	now := time.Now().UTC()
	traceID := observability.TraceIDFromContext(r.Context())
	reqID := observability.RequestIDFromContext(r.Context())

	var idemArg any
	if idemKey != "" {
		idemArg = idemKey
	}

	_, err = tx.Exec(r.Context(),
		`INSERT INTO orders
		(id, student_id, student_name, faculty, product_id, product_name, category, qty, unit_price, amount, payment_method, status, payment_status, idempotency_key, event_id, trace_id, request_id, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,'pending','pending',$12,$13,$14,$15,$16,$16)`,
		orderID, req.StudentID, studentName, faculty, req.ProductID, prodName, category,
		req.Qty, unitPrice, amount, req.PaymentMethod, idemArg, eventID, traceID, reqID, now,
	)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal menyimpan pesanan")
		return
	}

	eventData := map[string]any{
		"order_id":       orderID,
		"student_id":     req.StudentID,
		"student_name":   studentName,
		"faculty":        faculty,
		"product_id":     req.ProductID,
		"product_name":   prodName,
		"category":       category,
		"qty":            req.Qty,
		"unit_price":     unitPrice,
		"amount":         amount,
		"payment_method": req.PaymentMethod,
		"status":         "pending",
		"created_at":     now.Format(time.RFC3339Nano),
	}
	if err := s.enqueueOutbox(r.Context(), tx, eventID, "kantin.order.created", eventData); err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal menyimpan outbox pesanan")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal commit pesanan")
		return
	}

	go s.flushOutbox(context.Background())

	created := Order{
		ID:            orderID,
		StudentID:     req.StudentID,
		StudentName:   studentName,
		Faculty:       faculty,
		ProductID:     req.ProductID,
		ProductName:   prodName,
		Category:      category,
		Qty:           req.Qty,
		UnitPrice:     unitPrice,
		Amount:        amount,
		PaymentMethod: req.PaymentMethod,
		Status:        "pending",
		PaymentStatus: "pending",
		TraceID:       traceID,
		RequestID:     reqID,
		CreatedAt:     now.Format(time.RFC3339Nano),
		UpdatedAt:     now.Format(time.RFC3339Nano),
	}

	s.audit.Emit(r.Context(), auditclient.Record{
		ActorID:    actorOr(r, req.StudentID),
		ActorRole:  roleOr(r, "student"),
		Action:     "order.created",
		EntityType: "order",
		EntityID:   orderID,
		AfterData:  created,
		SourceIP:   r.Header.Get("X-Source-IP"),
		Result:     "success",
	})

	middleware.WriteJSON(w, http.StatusCreated, created)
}

func (s *Server) findOrderByIdempotency(ctx context.Context, idemKey string) (*Order, error) {
	var o Order
	var ca, ua time.Time
	err := s.pool.QueryRow(ctx,
		`SELECT id::text, student_id, student_name, faculty, product_id, product_name, category, qty,
		        unit_price::float8, amount::float8, payment_method, status, payment_status, trace_id, request_id, created_at, updated_at
		 FROM orders WHERE idempotency_key = $1`, idemKey,
	).Scan(&o.ID, &o.StudentID, &o.StudentName, &o.Faculty, &o.ProductID, &o.ProductName, &o.Category, &o.Qty,
		&o.UnitPrice, &o.Amount, &o.PaymentMethod, &o.Status, &o.PaymentStatus, &o.TraceID, &o.RequestID, &ca, &ua)
	if err != nil {
		return nil, err
	}
	o.CreatedAt = ca.UTC().Format(time.RFC3339Nano)
	o.UpdatedAt = ua.UTC().Format(time.RFC3339Nano)
	return &o, nil
}

func (s *Server) handleListOrders(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	studentID := q.Get("student_id")
	if role := r.Header.Get("X-Actor-Role"); role == "student" {
		if actor := r.Header.Get("X-Actor-ID"); actor != "" {
			studentID = actor
		}
	}
	limit := 30
	if l, err := strconv.Atoi(q.Get("limit")); err == nil && l > 0 && l <= 100 {
		limit = l
	}
	rows, err := s.pool.Query(r.Context(),
		`SELECT id::text, student_id, student_name, faculty, product_id, product_name, category, qty,
		        unit_price::float8, amount::float8, payment_method, status, payment_status, trace_id, request_id, created_at, updated_at
		 FROM orders
		 WHERE ($1 = '' OR student_id = $1)
		 ORDER BY created_at DESC LIMIT $2`,
		studentID, limit,
	)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal mengambil daftar pesanan")
		return
	}
	defer rows.Close()

	items := make([]Order, 0)
	for rows.Next() {
		var o Order
		var ca, ua time.Time
		if err := rows.Scan(&o.ID, &o.StudentID, &o.StudentName, &o.Faculty, &o.ProductID, &o.ProductName, &o.Category, &o.Qty,
			&o.UnitPrice, &o.Amount, &o.PaymentMethod, &o.Status, &o.PaymentStatus, &o.TraceID, &o.RequestID, &ca, &ua); err == nil {
			o.CreatedAt = ca.UTC().Format(time.RFC3339Nano)
			o.UpdatedAt = ua.UTC().Format(time.RFC3339Nano)
			items = append(items, o)
		}
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) handleGetOrder(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var o Order
	var ca, ua time.Time
	err := s.pool.QueryRow(r.Context(),
		`SELECT id::text, student_id, student_name, faculty, product_id, product_name, category, qty,
		        unit_price::float8, amount::float8, payment_method, status, payment_status, trace_id, request_id, created_at, updated_at
		 FROM orders WHERE id = $1`, id,
	).Scan(&o.ID, &o.StudentID, &o.StudentName, &o.Faculty, &o.ProductID, &o.ProductName, &o.Category, &o.Qty,
		&o.UnitPrice, &o.Amount, &o.PaymentMethod, &o.Status, &o.PaymentStatus, &o.TraceID, &o.RequestID, &ca, &ua)
	if errors.Is(err, pgx.ErrNoRows) {
		middleware.WriteError(w, http.StatusNotFound, "pesanan tidak ditemukan")
		return
	}
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "gagal mengambil detail pesanan")
		return
	}
	o.CreatedAt = ca.UTC().Format(time.RFC3339Nano)
	o.UpdatedAt = ua.UTC().Format(time.RFC3339Nano)
	middleware.WriteJSON(w, http.StatusOK, o)
}

func (s *Server) handlePaymentEvent(ctx context.Context, env messaging.Envelope) error {
	var data struct {
		OrderID string `json:"order_id"`
		Method  string `json:"method"`
		Status  string `json:"status"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx,
		`INSERT INTO processed_events (event_id, subject) VALUES ($1,$2) ON CONFLICT (event_id) DO NOTHING`,
		env.EventID, env.Subject,
	)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}

	var prevStatus string
	_ = tx.QueryRow(ctx, `SELECT status FROM orders WHERE id = $1`, data.OrderID).Scan(&prevStatus)

	orderStatus := "paid"
	payStatus := "completed"
	if env.Subject == "kantin.payment.failed" || data.Status == "failed" {
		orderStatus = "failed"
		payStatus = "failed"
	}

	_, err = tx.Exec(ctx,
		`UPDATE orders SET status = $2, payment_status = $3, payment_method = COALESCE(NULLIF($4,''), payment_method), updated_at = now() WHERE id = $1`,
		data.OrderID, orderStatus, payStatus, data.Method,
	)
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	s.audit.Emit(ctx, auditclient.Record{
		ActorID:    "order-service",
		ActorRole:  "service",
		Action:     "order.status_updated",
		EntityType: "order",
		EntityID:   data.OrderID,
		BeforeData: map[string]any{"status": prevStatus},
		AfterData:  map[string]any{"status": orderStatus, "payment_status": payStatus},
		Result:     "success",
	})
	return nil
}

func (s *Server) handleInventorySync(ctx context.Context, env messaging.Envelope) error {
	var data struct {
		ProductID  string `json:"product_id"`
		StockAfter int    `json:"stock_after"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx,
		`INSERT INTO processed_events (event_id, subject) VALUES ($1,$2) ON CONFLICT (event_id) DO NOTHING`,
		env.EventID, env.Subject,
	)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE products SET stock = $2, updated_at = now() WHERE id = $1`, data.ProductID, data.StockAfter)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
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
		Producer:   "order-service",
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
		middleware.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "unhealthy", "service": "order-service", "error": err.Error()})
		return
	}
	natsOK := s.nats != nil && s.nats.NC != nil && s.nats.NC.IsConnected()
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "order-service", "nats_connected": natsOK})
}

func actorOr(r *http.Request, fallback string) string {
	if v := r.Header.Get("X-Actor-ID"); v != "" {
		return v
	}
	return fallback
}

func roleOr(r *http.Request, fallback string) string {
	if v := r.Header.Get("X-Actor-Role"); v != "" {
		return v
	}
	return fallback
}

func main() {
	serviceName := getEnv("SERVICE_NAME", "order-service")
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
		logger.Error("koneksi order_db gagal", "error", err)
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
	srv := &Server{
		pool:         pool,
		nats:         nc,
		audit:        audit,
		inventoryURL: os.Getenv("INVENTORY_URL"),
		httpClient:   &http.Client{Timeout: 3 * time.Second},
		logger:       logger,
	}

	if err := srv.seedPasswords(ctx); err != nil {
		logger.Warn("seed password default gagal", "error", err)
	}

	go nc.Consume(ctx, "kantin.payment.completed", "order-payment-completed", srv.handlePaymentEvent)
	go nc.Consume(ctx, "kantin.payment.failed", "order-payment-failed", srv.handlePaymentEvent)
	go nc.Consume(ctx, "kantin.inventory.updated", "order-inventory-sync", srv.handleInventorySync)
	go nc.Consume(ctx, "kantin.inventory.adjusted", "order-inventory-adjust-sync", srv.handleInventorySync)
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
	mux.HandleFunc("POST /auth/login", srv.handleLogin)
	mux.HandleFunc("POST /auth/logout", srv.handleLogout)
	mux.HandleFunc("GET /products", srv.handleListProducts)
	mux.HandleFunc("GET /products/{id}", srv.handleGetProduct)
	mux.HandleFunc("POST /products", srv.handleCreateProduct)
	mux.HandleFunc("PATCH /products/{id}", srv.handleUpdateProduct)
	mux.HandleFunc("GET /orders", srv.handleListOrders)
	mux.HandleFunc("GET /orders/{id}", srv.handleGetOrder)
	mux.HandleFunc("POST /orders", srv.handleCreateOrder)

	handler := middleware.CORS(middleware.Timeout(8*time.Second, middleware.TraceAndLog(serviceName, logger, mux)))
	httpSrv := &http.Server{Addr: ":" + getEnv("PORT", "8001"), Handler: handler}

	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
	}()

	logger.Info("order-service berjalan", "port", getEnv("PORT", "8001"))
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

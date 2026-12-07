package db

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Connect establishes a pgxpool connection with bounded startup retries.
func Connect(ctx context.Context, dsn string, logger *slog.Logger) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("DSN tidak valid: %w", err)
	}
	cfg.MaxConns = 10
	cfg.MinConns = 1

	var lastErr error
	for attempt := 1; attempt <= 30; attempt++ {
		pool, err := pgxpool.NewWithConfig(ctx, cfg)
		if err == nil {
			pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			perr := pool.Ping(pingCtx)
			cancel()
			if perr == nil {
				return pool, nil
			}
			pool.Close()
			lastErr = perr
		} else {
			lastErr = err
		}
		logger.Warn("menunggu PostgreSQL", "attempt", attempt, "error", lastErr)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return nil, fmt.Errorf("gagal terhubung ke PostgreSQL: %w", lastErr)
}

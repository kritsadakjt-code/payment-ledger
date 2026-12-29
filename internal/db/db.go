package db

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Connect opens a connection pool and verifies the database is reachable.
// It retries with a growing delay so the service tolerates PostgreSQL
// starting a few seconds after it (typical with docker compose).
func Connect(ctx context.Context, url string, logger *slog.Logger) (*pgxpool.Pool, error) {
	// เเปลง connection string เป็น *pgxpool.Config เพื่อให้ set ค่าได้
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		// ไม่ห่อ url ลงใน error เพราะมีรหัสผ่านอยู่ข้างใน
		return nil, fmt.Errorf("parse database url: %w", err)
	}

	cfg.MaxConns = 20
	cfg.MinConns = 2
	cfg.MaxConnLifetime = 30 * time.Minute // ป้องกัน connection leak

	// สร้าง connection pool
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}

	const attempts = 10
	var lastErr error
	for i := 1; i <= attempts; i++ {
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		// ต่อ db ผ่าน pool
		lastErr = pool.Ping(pingCtx)
		// ยกเลิกทันทีหลัง ping เพื่อคืน resource (timer)
		cancel()

		// ถ้า ping สําเร็จ
		if lastErr == nil {
			return pool, nil
		}

		logger.Warn("database not ready, retrying", "attempt", i, "max_attempts", attempts, "error", lastErr)

		select {
		case <-ctx.Done(): // ยกเลิกทันที เช่น ถ้าผู้ใช้กด ctrl + c
			pool.Close()
			return nil, ctx.Err()
		case <-time.After(time.Duration(i) * 500 * time.Millisecond): // เพิ่มเวลา retry เเบบ backoff เพื่อไม่ให้ user retry พร้อมกัน
			// ไม่ใช้ sleep เพราะ จะกดยกเลิกทันทีไม่ได้ เพราะ sleep อยู่
		}
	}

	pool.Close()
	return nil, fmt.Errorf("database not reachable after %d attempts: %w", attempts, lastErr)
}

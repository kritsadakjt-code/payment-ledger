package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kritsadakjt-code/payment-ledger/internal/config"
	"github.com/kritsadakjt-code/payment-ledger/internal/db"
	"github.com/kritsadakjt-code/payment-ledger/internal/httpserver"
	"github.com/kritsadakjt-code/payment-ledger/internal/logging"
	"github.com/kritsadakjt-code/payment-ledger/internal/telemetry"
)

func main() {
	if err := run(); err != nil {
		slog.Error("service stopped with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// create a handler with the log format based on mode
	logger, err := logging.New(os.Stdout, cfg.LogLevel, cfg.Env)
	if err != nil {
		return err
	}

	// set defualt log ทุก log line จากนี้จะมี service และ env ติดไปเอง
	logger = logger.With("service", cfg.ServiceName, "env", cfg.Env)
	slog.SetDefault(logger)

	// สร้าง context ที่จะถูกยกเลิกเมื่อโปรแกรมได้รับ SIGINT (Ctrl+C) หรือ SIGTERM
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdownTracing, err := telemetry.Setup(ctx, cfg.ServiceName, cfg.Env, cfg.OTLPEndpoint)
	if err != nil {
		return err
	}

	pool, err := db.Connect(ctx, cfg.DatabaseURL, logger)
	if err != nil {
		return err
	}

	defer pool.Close()
	logger.Info("database connected")

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpserver.New(logger, pool), // เเนบ log ไปกับทุก request
		ReadHeaderTimeout: 5 * time.Second,              // กัน Slowloris attack ส่งข้อมูลมาทีละนิดทําให้ server รอข้อมูลนานจนกว่าจะครบ ทําให้ server ไม่เวลาไปรับ connection จาก user ปกติ
	}

	// เปิด server ใน goroutine แยก เพื่อไม่ให้ ListenAndServe บล็อก main goroutine
	// ไม่งั้น main จะไปไม่ถึงส่วนที่รอ signal ข้างล่าง
	errCh := make(chan error, 1) // buffer ขนาด 1 เป็นการจอง queue ใน array เพื่อให้ sender ส่งได้เลยไม่ต้องรอ receiver จากนั้นค่อยให้ receiver มาดึงจาก queue ไป ถ้าไม่มี buffer sender จะ block การทํางานจนกว่า receiver มารับ อาจเกิด goroutine leak, ถ้า buffer เต็มจะบล็อกรอ
	go func() {
		logger.Info("http server listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err // ส่งได้เเค่ 1 ครั้งเพราะ buffer = 1 รอบต่อไปจะบล็อก ต้องรอ receiver รับก่อนถึงจะส่งได้
		}
	}()

	// รอสองเหตุการณ์อย่างใดอย่างหนึ่ง: server ล่มเอง หรือได้รับ signal ให้ปิด
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done(): // ได้รับ signal ว่าต้องปิดเเล้ว เเต่ยังไม่ปิด
		logger.Info("shutdown signal received, draining connections")
	}

	// ต้องใช้ context ใหม่ที่ "ยังไม่ถูกยกเลิก" สำหรับ Shutdown
	// เพราะ ctx เดิมถูกยกเลิกไปแล้วตอนได้รับ signal (ctx.Done() ที่เพิ่ง trigger)
	// ถ้าใช้ ctx เดิมต่อ Shutdown จะถูกยกเลิกทันทีโดยไม่รอ request ที่ค้างอยู่เลย
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	// ยกเลิก context นี้หลังจาก run() ทํางานเสร็จ ก่อน 15 วิเพื่อ clear memory
	defer cancel()

	// ปิด HTTP ก่อน (รอ request ที่ค้างให้จบ) แล้วค่อย flush trace เป็นอย่างสุดท้าย
	// เพื่อให้ span ของ request ที่เพิ่งจบไม่ตกหล่น
	// สําหรับ shutdown จริงๆ
	srvErr := srv.Shutdown(shutdownCtx)
	traceErr := shutdownTracing(shutdownCtx)
	if err := errors.Join(srvErr, traceErr); err != nil {
		return err
	}

	logger.Info("shutdown complete")
	return nil
}

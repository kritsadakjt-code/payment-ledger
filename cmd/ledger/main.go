package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/kritsadakjt-code/payment-ledger/internal/config"
	"github.com/kritsadakjt-code/payment-ledger/internal/httpserver"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("service stopped with error: %v", err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err!=nil{
		return err
	}
	// สร้าง context ที่จะถูกยกเลิกเมื่อโปรแกรมได้รับ SIGINT (Ctrl+C) หรือ SIGTERM
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpserver.New(),
		ReadHeaderTimeout: 5 * time.Second, // กัน Slowloris attack
	}

	// เปิด server ใน goroutine แยก เพื่อไม่ให้ ListenAndServe บล็อก main goroutine
	// ไม่งั้น main จะไปไม่ถึงส่วนที่รอ signal ข้างล่าง
	errCh := make(chan error, 1)
	go func() {
		log.Printf("http server listening on %s (service=%s env=%s)", srv.Addr, cfg.ServiceName, cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	// รอสองเหตุการณ์อย่างใดอย่างหนึ่ง: server ล่มเอง หรือได้รับ signal ให้ปิด
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		log.Println("shutdown signal received, draining connections")
	}

	// ต้องใช้ context ใหม่ที่ "ยังไม่ถูกยกเลิก" สำหรับ Shutdown
	// เพราะ ctx เดิมถูกยกเลิกไปแล้วตอนได้รับ signal (ctx.Done() ที่เพิ่ง trigger)
	// ถ้าใช้ ctx เดิมต่อ Shutdown จะถูกยกเลิกทันทีโดยไม่รอ request ที่ค้างอยู่เลย
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}

	log.Println("shutdown complete")
	return nil
}
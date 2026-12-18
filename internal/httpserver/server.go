package httpserver

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

// ใช้ interface เเทน การต่อ *pgxpool.Pool จริงๆ เพื่อให้ test ง่ายด้วย
type Pinger interface {
	Ping(ctx context.Context) error
}

// set log เเนบไปกับทุก request
func New(logger *slog.Logger, db Pinger) http.Handler {
	mux := http.NewServeMux()

	// เช็ค service ยังทํางานอยู่มั้ยถ้าไม่ก็อาจจะสั่ง restart
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	// เช็คพร้อมรับ traffic มั้ย
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := db.Ping(ctx); err != nil {
			logger.WarnContext(ctx, "readiness check failed", "error", err)
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready"))
	})

	// ต้องผ่าน accesslog ก่อนทุก request
	return accessLog(logger, mux)
}

// สร้าง struct สําหรับ ส่ง writer ให้ next.ServeHTTP()
type statusWriter struct {
	http.ResponseWriter
	status int
}

// เขียน status ผ่าน interface WriteHeader ของ http.ResponseWriter
func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func accessLog(logger *slog.Logger, next http.Handler) http.Handler {
	// w = เขียนตอบหลับ client เช่น header, body, status ส่วน r = อ่าน request
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		// statusWriter ครอบ http.ResponseWriter เพื่อนํา interface มาเขียนใส่ค่า เพื่อให้สามารถเขียนตอบกลับได้ เพราะ http.ResponseWriter เป็น inteface เขียนตอบกลับตรงๆ ไม่ได้
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		// handler ตัวถัดไป
		next.ServeHTTP(sw, r)

		// healthcheck ถูกยิงทุก few วินาทีโดย orchestrator จึงลดเป็น debug กัน log ท่วม
		// mode debug เท่านั้นถึงจะให้เเสดง log health
		level := slog.LevelInfo
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			level = slog.LevelDebug
		}

		// r.Context() สําหรับดึงข้อมูล จาก *http.Request เช่น trace_id, user_info ที่มาจาก middleware, สําหรับส่งสัญญาณให้ handler หยุด เช่น เมื่อ client ตัด conection เเล้ว

		logger.Log(r.Context(), level, "http request",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", sw.status),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		)
	})
}

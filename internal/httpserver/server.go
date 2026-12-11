package httpserver

import (
	"log/slog"
	"net/http"
	"time"
)

// set log เเนบไปกับทุก request
func New(logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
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
		start:= time.Now()
		// statusWriter ครอบ http.ResponseWriter เพื่อนํา interface มาเขียนใส่ค่า เพื่อให้สามารถเขียนตอบกลับได้ เพราะ http.ResponseWriter เป็น inteface เขียนตอบกลับตรงๆ ไม่ได้
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		// handler ตัวถัดไป 
		next.ServeHTTP(sw,r)

		// healthcheck ถูกยิงทุก few วินาทีโดย orchestrator จึงลดเป็น debug กัน log ท่วม
		// mode debug เท่านั้นถึงจะให้เเสดง log health
		level := slog.LevelInfo
		if r.URL.Path == "/healthz" {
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
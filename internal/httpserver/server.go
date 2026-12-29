package httpserver

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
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

		// สร้าง span ลูกของ span ที่ otelhttp สร้างไว้ (GET /readyz) เเบบ manaul ผ่าน context
		// ctx คือข้อมูลที่จะส่งต่อ
		ctx, span := otel.Tracer("payment-ledger/httpserver").Start(r.Context(), "db.ping")
		defer span.End() // ปิด span เเต่ละช่วงงาน เพื่อบันทึกเวลาเเละส่งไปยัง backend ได้

		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()

		if err := db.Ping(ctx); err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, "database ping failed")
			logger.WarnContext(ctx, "readiness check failed", "error", err)
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready"))
	})

	// ครอบ accesslog เพื่อสร้าง span ทุก request 
	// ทําให้ accessLog อ่าน trace_id จาก context ได้
	// ต้องผ่าน accesslog ก่อนทุก request
	return otelhttp.NewHandler(accessLog(logger, mux), "http.server", otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string {
		return r.Method + " " + r.URL.Path

	}))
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

		attrs := []slog.Attr{
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", sw.status),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		}

		// ผูก trace กับ log: copy trace_id ไปค้นใน Jaeger ได้เลย
		if sc := trace.SpanContextFromContext(r.Context()); sc.IsValid() {
			attrs = append(attrs,
				slog.String("trace_id", sc.TraceID().String()),
				slog.String("span_id", sc.SpanID().String()),
			)
		}

		logger.LogAttrs(r.Context(), level, "http request", attrs...)
	})
}

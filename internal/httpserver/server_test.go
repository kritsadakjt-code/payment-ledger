package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakePinger stands in for the real database pool.
type fakePinger struct{ err error }

// ping เป็น method ของ fakePinger go ไม่มี class เลยต้องเขียนผ่าน type 
func (f fakePinger) Ping(context.Context) error  {
	return f.err
}

func newHandler(level slog.Level, pingErr error) (http.Handler, *bytes.Buffer)  {
	buf := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: level}))
	return New(logger, fakePinger{err: pingErr}), buf
}

// helper send request
func do(h http.Handler, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestEndpoints(t *testing.T) {
	dbDown := errors.New("db down")

	tests := []struct {
		name       string
		path       string
		pingErr    error
		wantStatus int
		wantBody   string // leave it empty = skip body validation
	}{
		{"healthz ok", "/healthz", nil, http.StatusOK, "ok"},
		{"healthz stays ok when db is down", "/healthz", dbDown, http.StatusOK, "ok"},
		{"readyz ok when db is up", "/readyz", nil, http.StatusOK, "ready"},
		{"readyz 503 when db is down", "/readyz", dbDown, http.StatusServiceUnavailable, "database unavailable"},
		{"unknown route", "/nope", nil, http.StatusNotFound, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := newHandler(slog.LevelInfo, tc.pingErr)
			rec := do(h, http.MethodGet, tc.path)
			if rec.Code != tc.wantStatus {
				t.Fatalf("GET %s status = %d, want %d", tc.path, rec.Code, tc.wantStatus)
			}
			if tc.wantBody != "" && strings.TrimSpace(rec.Body.String()) != tc.wantBody {
				t.Fatalf("GET %s body = %q, want %q", tc.path, rec.Body.String(), tc.wantBody)
			}
		})
	}

}

func TestMethodNotAllowed(t *testing.T) {
	h, _ := newHandler(slog.LevelInfo, nil) // nil = no error 
	if rec := do(h, http.MethodPost, "/healthz"); rec.Code != http.StatusMethodNotAllowed{
		t.Fatalf("POST /healthz status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestAccessLog_RecordsRequest(t *testing.T) {
	h, buf := newHandler(slog.LevelInfo, nil)
	do(h, http.MethodGet, "/nope") // just check the log, any path is find

	var rec map[string]any
	if err := json.Unmarshal(buf.Bytes(), &rec); err != nil {
		t.Fatalf("log is not valid JSON: %v\n%s", err, buf.String())
	}

	want := map[string]any{
		"msg":    "http request",
		"method": "GET",
		"path":   "/nope",
		"status": float64(404), // JSON numbers are decoded as flaot64, then validated futher
	}

	for k, v := range want {
		if rec[k] != v {
			t.Errorf("log field %q = %v, want %v", k, rec[k], v)
		}
	}
	if _, ok := rec["duration_ms"]; !ok {
		t.Error("log field duration_ms is missing")
	}
}

func TestAccessLog_ProbesAreDebugOnly(t *testing.T) {
	for _, path := range []string{"/healthz", "/readyz"}{
		t.Run(path, func(t *testing.T) {
			h, buf := newHandler(slog.LevelInfo, nil)
			do(h, http.MethodGet, path)
			if buf.Len() != 0 {
				// t.Fatal / t.Fatalf / t.Fail / t.FailNow เป็น test failure path, go coverage ถือว่าผ่านถ้าไม่เข้า if 
				t.Fatalf("probe logged at info level: %s", buf.String()) // Fatalf หยุด โปรเเกรมเลย
			}

			h, buf = newHandler(slog.LevelDebug, nil)
			do(h, http.MethodGet, path)
			if buf.Len() == 0 {
				t.Fatal("probe not logged at debug level")
			}
			
		})
	}
}
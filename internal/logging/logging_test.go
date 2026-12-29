package logging

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestNew_InvalidLevel(t *testing.T) {
	// io.discard, discard any data written to it
	if _, err := New(io.Discard, "verbose", "local"); err == nil {
		t.Fatal("New() with invalid level: error = nil, want error")
	}
}

func TestNew_JSONOutputOutsideLocal(t *testing.T) {
	// retain the log data written to it for inspection/verification
	var buf bytes.Buffer
	logger, err := New(&buf, "info", "prod")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	logger.Info("hello", "k", "v")

	// parse json -> go value
	var rec map[string]any
	if err := json.Unmarshal(buf.Bytes(), &rec); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
	}

	if rec["msg"] != "hello" || rec["k"] != "v" || rec["level"] != "INFO" {
		t.Fatalf("unexpected record: %v", rec)
	}
}

func TestNew_TextOutputInLocal(t *testing.T) {
	var buf bytes.Buffer
	logger, err := New(&buf, "info", "local")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	logger.Info("hello")

	out := buf.String()
	// if it's JSON, it invalid
	if json.Valid(buf.Bytes()) {
		t.Fatalf("local output should be text, got JSON: %s", out)
	}

	if !strings.Contains(out, "msg=hello") {
		t.Fatalf("output %q does not contain msg=hello", out)
	}
}

func TestNew_LevelFiltering(t *testing.T) {
	var buf bytes.Buffer
	logger, err := New(&buf, "warn", "prod")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	// the buffer should be emtpy because the log level is set to WARN, so INFO logs are filtered out
	logger.Info("should be dropped")
	if buf.Len() != 0 {
		t.Fatalf("info log written at warn level: %s", buf.String())
	}

	// the buffer should not be emtpy because the log level = warn
	logger.Warn("should be kept")
	if buf.Len() == 0 {
		t.Fatal("warn log was dropped at warn level")
	}
}

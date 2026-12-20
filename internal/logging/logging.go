package logging

import (
	"fmt"
	"io"
	"log/slog"
)

// สําหรับ set รูปเเบบ log ตาม mode
func New(w io.Writer, level, env string) (*slog.Logger, error) {
	// debug | info | warn | error
	var lvl slog.Level
	// parse text -> level (bytes)
	if err := lvl.UnmarshalText([]byte(level)); err != nil {
		return nil, fmt.Errorf("invalid LOG_LEVEL %q (want debug|info|warn|error): %w", level, err)
	}

	opts := &slog.HandlerOptions{Level: lvl}

	var h slog.Handler
	if env == "local" {
		h = slog.NewTextHandler(w, opts)
	} else {
		h = slog.NewJSONHandler(w, opts)
	}
	// create a logger wrapping the handler
	return slog.New(h), nil
}

package config

import (
	"strings"
	"testing"
)

var envKeys = []string{"SERVICE_NAME", "ENV", "HTTP_ADDR", "LOG_LEVEL", "DATABASE_URL", "OTEL_EXPORTER_OTLP_ENDPOINT"}

func setEnv(t *testing.T, env map[string]string) {
	// บอก testing ว่า func นี้เป็น helper
	t.Helper()
	for _, k := range envKeys {
		// set env สําหรับ test
		t.Setenv(k, env[k]) // key, value
	}
}

func TestLoad_Defaults(t *testing.T) {
	// set db_url because haven't default value
	setEnv(t, map[string]string{"DATABASE_URL": "postgres://u:p@localhost/db"})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	// expect, compare result form Load()
	want := Config{
		ServiceName: "ledger",
		Env:         "local",
		HTTPAddr:    ":8080",
		LogLevel:    "info",
		DatabaseURL: "postgres://u:p@localhost/db",
	}

	if cfg != want {
		t.Fatalf("Load() = %+v, want %+v", cfg, want)
	}
}

func TestLoad_Overrides(t *testing.T) {
	setEnv(t, map[string]string{
		"SERVICE_NAME": "transfer",
		"ENV":          "prod",
		"HTTP_ADDR":    ":9090",
		"LOG_LEVEL":    "debug",
		"DATABASE_URL": "postgres://u:p@db/ledger",
	})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.ServiceName != "transfer" || cfg.Env != "prod" || cfg.HTTPAddr != ":9090" || cfg.LogLevel != "debug" || cfg.DatabaseURL != "postgres://u:p@db/ledger" {
		t.Fatalf("overrides not applied: %+v", cfg)
	}
}

func TestLoad_Invalid(t *testing.T) {
	tests := []struct {
		name     string
		env      map[string]string
		wantErrs []string
	}{
		{
			name:     "missing database url",
			env:      map[string]string{},
			wantErrs: []string{"DATABASE_URL is required"},
		},
		{
			name:     "unknown env",
			env:      map[string]string{"ENV": "prodd", "DATABASE_URL": "postgres://x"},
			wantErrs: []string{"ENV must be one of"},
		},
		{
			name:     "reports every problem at once",
			env:      map[string]string{"ENV": "prodd"},
			wantErrs: []string{"ENV must be one of", "DATABASE_URL is required"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			setEnv(t, tc.env)

			_, err := Load()
			if err == nil {
				t.Fatal("Load() error = nil, want error")
			}
			for _, want := range tc.wantErrs {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not contain %q", err.Error(), want)
				}
			}
		})
	}
}

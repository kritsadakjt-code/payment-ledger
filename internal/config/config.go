package config

import (
	"errors"
	"fmt"
	"os"
)

type Config struct {
	ServiceName  string
	Env          string // local | dev | staging | prod
	HTTPAddr     string
	LogLevel     string // debug | info | warn | error
	DatabaseURL  string
	OTLPEndpoint string // optional: host:port ของ OTLP gRPC, ว่าง = ปิด tracing
}

func Load() (Config, error) {
	cfg := Config{
		ServiceName: getenv("SERVICE_NAME", "ledger"),
		Env:         getenv("ENV", "local"),
		HTTPAddr:    getenv("HTTP_ADDR", ":8080"),
		LogLevel:    getenv("LOG_LEVEL", "info"),
		// ไม่มี default ป้องกัน deploy จริงเเล้วลืมใส่ อาจทําไปรัน db ตัวอื่นที่เป็น default
		DatabaseURL:  os.Getenv("DATABASE_URL"),
		OTLPEndpoint: os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"),
	}

	if err := cfg.validate(); err != nil {
		return Config{}, fmt.Errorf("invalid configuration: %w", err)
	}
	return cfg, nil
}

func (c Config) validate() error {
	var errs []error

	switch c.Env {
	case "local", "dev", "staging", "prod":
	default:
		errs = append(errs, fmt.Errorf("ENV must be one of local|dev|staging|prod, got %q", c.Env))
	}

	if c.HTTPAddr == "" {
		errs = append(errs, errors.New("HTTP_ADDR must not be empty"))
	}

	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}

	return errors.Join(errs...) // nil ถ้า errs ว่าง
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

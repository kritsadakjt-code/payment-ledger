// Package telemetry configures OpenTelemetry tracing for the service.
package telemetry

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

// Setup installs the global propagator and tracer provider. When endpoint is
// empty tracing stays a no-op. The returned function flushes buffered spans
// and must be called on shutdown.
func Setup(ctx context.Context, serviceName, env, endpoint string) (func(context.Context) error, error) {
	// ตั้งเสมอ แม้ปิด tracing, service ต้องส่งต่อ traceparent ที่ได้รับมา เพื่อไม่ให้ trace ขาด
	// ตั้ง global propagator เพื่อให้ทุก instrument เช่น (otelhttp/otelgrpc) จะเรียกตัวนี้เพื่อ อ่าน/เขียน traceparent ข้าม service
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, // for reading and writing traceparent according to the W3C standard
 		propagation.Baggage{}, // for reading and writing additional data
	))

	// ปกติ error ภายใน SDK เงียบมากทําให้ไม่เห็น err ต้องส่งเข้า slog ให้เห็นตอน debug
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		slog.Warn("opentelemetry error", "error", err)
	}))

	if endpoint == "" {
		slog.Info("tracing disabled: OTEL_EXPORTER_OTLP_ENDPOINT is empty")
		return func(context.Context) error { return nil }, nil
	}

	// sending data for ui
	exporter, err := otlptracegrpc.New(ctx,
		otlptracegrpc.WithEndpoint(endpoint),
		otlptracegrpc.WithInsecure(), // local เท่านั้น; ของจริงต้องใช้ TLS
	)
	if err != nil {
		return nil, fmt.Errorf("create otlp exporter: %w", err)
	}

	// store the sevice and env this came from
	res := resource.NewWithAttributes(
		semconv.SchemaURL,
		semconv.ServiceName(serviceName),
		semconv.DeploymentEnvironment(env),
	)

	// create a tracer for exporting span
	tp := sdktrace.NewTracerProvider(
		// export in batches every 1 second (the default is 5 seconds, which is too slow for development)
		sdktrace.WithBatcher(exporter, sdktrace.WithBatchTimeout(time.Second)),
		// sent the data along with the request
		sdktrace.WithResource(res),
	)
	// set as the global
	otel.SetTracerProvider(tp)

	slog.Info("tracing enabled", "endpoint", endpoint)
	return tp.Shutdown, nil

}

// Package telemetry wires traces, metrics and logs to OpenTelemetry.
package telemetry

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// Setup installs the global tracer, meter, propagator and default slog logger.
// Logs always go to stdout as JSON. An empty endpoint exports nothing; otherwise
// it is an OTLP/HTTP base URL such as "http://collector:4318".
// Call shutdown before exit to flush what is still buffered.
func Setup(ctx context.Context, service, endpoint string) (shutdown func(context.Context) error, err error) {
	host, err := os.Hostname()
	if err != nil {
		return nil, fmt.Errorf("telemetry resource: %w", err)
	}
	res, err := resource.Merge(resource.Default(),
		// The instance keeps the metrics of replicas apart.
		resource.NewSchemaless(attribute.String("service.name", service), attribute.String("service.instance.id", host)))
	if err != nil {
		return nil, fmt.Errorf("telemetry resource: %w", err)
	}
	var logs slog.Handler = traceHandler{slog.NewJSONHandler(os.Stdout, nil)}
	// Export errors go to stdout only: sending them through OTLP would loop.
	stdout := slog.New(logs)
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) { stdout.Warn("telemetry", "error", err) }))

	// The tracer exists even without an exporter so logs always carry a trace_id.
	traces := []sdktrace.TracerProviderOption{sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.ParentBased(rootSampler{}))}
	metrics := []sdkmetric.Option{sdkmetric.WithResource(res)}
	var stops []func(context.Context) error
	if endpoint != "" {
		u, err := url.Parse(endpoint)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return nil, fmt.Errorf("invalid OTLP endpoint %q: want http(s)://host:port", endpoint)
		}
		base := strings.TrimSuffix(endpoint, "/")
		te, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(base+"/v1/traces"))
		if err != nil {
			return nil, fmt.Errorf("trace exporter: %w", err)
		}
		me, err := otlpmetrichttp.New(ctx, otlpmetrichttp.WithEndpointURL(base+"/v1/metrics"))
		if err != nil {
			return nil, fmt.Errorf("metric exporter: %w", err)
		}
		le, err := otlploghttp.New(ctx, otlploghttp.WithEndpointURL(base+"/v1/logs"))
		if err != nil {
			return nil, fmt.Errorf("log exporter: %w", err)
		}
		traces = append(traces, sdktrace.WithBatcher(te))
		metrics = append(metrics, sdkmetric.WithReader(sdkmetric.NewPeriodicReader(me)))
		lp := sdklog.NewLoggerProvider(sdklog.WithResource(res), sdklog.WithProcessor(sdklog.NewBatchProcessor(le)))
		stops = append(stops, lp.Shutdown)
		logs = slog.NewMultiHandler(logs, otelslog.NewHandler(service, otelslog.WithLoggerProvider(lp)))
	}

	tp := sdktrace.NewTracerProvider(traces...)
	mp := sdkmetric.NewMeterProvider(metrics...)
	stops = append(stops, tp.Shutdown, mp.Shutdown)
	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	slog.SetDefault(slog.New(logs))

	return func(ctx context.Context) error {
		var errs []error
		for _, stop := range stops {
			errs = append(errs, stop(ctx))
		}
		return errors.Join(errs...)
	}, nil
}

// rootSampler records every new trace except one started by an outgoing call:
// that is background polling or a health probe, not work anyone asked for.
type rootSampler struct{}

func (rootSampler) ShouldSample(p sdktrace.SamplingParameters) sdktrace.SamplingResult {
	if p.Kind == trace.SpanKindClient {
		return sdktrace.NeverSample().ShouldSample(p)
	}
	return sdktrace.AlwaysSample().ShouldSample(p)
}

func (rootSampler) Description() string { return "DropClientRoots" }

// traceHandler adds the trace_id of the context to each record.
type traceHandler struct{ slog.Handler }

func (h traceHandler) Handle(ctx context.Context, r slog.Record) error {
	if sc := trace.SpanContextFromContext(ctx); sc.HasTraceID() {
		r.AddAttrs(slog.String("trace_id", sc.TraceID().String()))
	}
	return h.Handler.Handle(ctx, r)
}

func (h traceHandler) WithAttrs(a []slog.Attr) slog.Handler {
	return traceHandler{h.Handler.WithAttrs(a)}
}

func (h traceHandler) WithGroup(name string) slog.Handler {
	return traceHandler{h.Handler.WithGroup(name)}
}

// Copyright 2025 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package szlog

import (
	"context"
	"fmt"
	"io"
	"os"

	szuri "github.com/sentinez/common/sznet/uri"
	"go.opentelemetry.io/contrib/bridges/otelzap"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	otellog "go.opentelemetry.io/otel/log"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
	semconv "go.opentelemetry.io/otel/semconv/v1.40.0"
	"go.uber.org/zap/zapcore"
)

// OTLPConfig configures the OpenTelemetry Protocol (OTLP/gRPC) log exporter.
type OTLPConfig struct {
	// Endpoint is the collector address, e.g. "localhost:4317".
	// When empty, the standard OTEL_EXPORTER_OTLP_* env vars are honored.
	Endpoint string
	// Insecure disables transport security.
	Insecure bool
	// Headers are sent with every export request.
	Headers map[string]string
	// ServiceName is reported as the service.name resource attribute.
	ServiceName string
	// ServiceVersion is reported as the service.version resource attribute.
	ServiceVersion string
}

// OTLPConfigOf returns the config exporting to the collector of uri as
// serviceName: "https://host:port" uses TLS, "http://host:port" does not.
func OTLPConfigOf(uri, serviceName string) (OTLPConfig, error) {
	u, err := szuri.Parse(uri)
	if err != nil {
		return OTLPConfig{}, fmt.Errorf("otlp uri: %w", err)
	}

	secure, err := u.Secure("http", "https")
	if err != nil {
		return OTLPConfig{}, fmt.Errorf("otlp uri: %w", err)
	}

	host, err := u.Host()
	if err != nil {
		return OTLPConfig{}, fmt.Errorf("otlp uri: %w", err)
	}

	return OTLPConfig{
		Endpoint:    host,
		Insecure:    !secure,
		ServiceName: serviceName,
	}, nil
}

// SetupOTLP installs a global OpenTelemetry LoggerProvider that exports logs
// over OTLP/gRPC. Every logger created by this package (before or after this
// call) forwards its records to it, unless it was given its own provider with
// WithOTLPProvider. The returned function flushes pending records and shuts
// the exporter down; call it on service exit.
func SetupOTLP(ctx context.Context,
	cfg OTLPConfig) (func(context.Context) error, error) {
	provider, err := NewOTLPProvider(ctx, cfg)
	if err != nil {
		return nil, err
	}
	otel.SetLoggerProvider(provider)

	return provider.Shutdown, nil
}

// NewOTLPProvider builds an OTLP/gRPC LoggerProvider without installing it
// globally. Hand it to a single logger with WithOTLPProvider; the caller owns
// the provider and must Shutdown it to flush pending records.
func NewOTLPProvider(ctx context.Context,
	cfg OTLPConfig) (*sdklog.LoggerProvider, error) {
	exporter, err := otlploggrpc.New(ctx, exporterOptions(cfg)...)
	if err != nil {
		return nil, fmt.Errorf("szlog: create otlp log exporter: %w", err)
	}

	res, err := newResource(ctx, cfg)
	if err != nil {
		return nil, err
	}

	return sdklog.NewLoggerProvider(
		sdklog.WithResource(res),
		sdklog.WithProcessor(sdklog.NewBatchProcessor(exporter)),
	), nil
}

func exporterOptions(cfg OTLPConfig) []otlploggrpc.Option {
	var opts []otlploggrpc.Option
	if cfg.Endpoint != "" {
		opts = append(opts, otlploggrpc.WithEndpoint(cfg.Endpoint))
	}
	if cfg.Insecure {
		opts = append(opts, otlploggrpc.WithInsecure())
	}
	if len(cfg.Headers) > 0 {
		opts = append(opts, otlploggrpc.WithHeaders(cfg.Headers))
	}

	return opts
}

// newResource merges the configured service attributes into the default
// resource.
func newResource(ctx context.Context,
	cfg OTLPConfig) (*resource.Resource, error) {
	var attrs []attribute.KeyValue
	if cfg.ServiceName != "" {
		attrs = append(attrs, semconv.ServiceName(cfg.ServiceName))
	}
	if cfg.ServiceVersion != "" {
		attrs = append(attrs, semconv.ServiceVersion(cfg.ServiceVersion))
	}
	if len(attrs) == 0 {
		return resource.Default(), nil
	}

	extra, err := resource.New(ctx, resource.WithAttributes(attrs...))
	if err != nil {
		return nil, fmt.Errorf("szlog: create otlp resource: %w", err)
	}

	res, err := resource.Merge(resource.Default(), extra)
	if err != nil {
		return nil, fmt.Errorf("szlog: merge otlp resource: %w", err)
	}

	return res, nil
}

// Option customizes a logger created by NewLog or NewLogCloser.
type Option func(*loggingOptions)

type loggingOptions struct {
	provider otellog.LoggerProvider
	exporter EventExporter
	writer   io.Writer
	noOTLP   bool
}

// WithWriter writes this logger's JSON lines to w instead of the stdout.
func WithWriter(w io.Writer) Option {
	return func(o *loggingOptions) { o.writer = w }
}

// writeSyncer the locked writer of the JSON lines: the stdout unless
// WithWriter was given.
func (o loggingOptions) writeSyncer() zapcore.WriteSyncer {
	if o.writer == nil {
		return zapcore.Lock(os.Stdout)
	}

	return zapcore.Lock(zapcore.AddSync(o.writer))
}

// WithOTLPProvider exports this logger's records through p instead of the
// global LoggerProvider, so it can use its own OTLP endpoint and resource.
func WithOTLPProvider(p otellog.LoggerProvider) Option {
	return func(o *loggingOptions) { o.provider = p }
}

// WithoutOTLP keeps this logger's records out of OTLP, even once SetupOTLP
// installed a global LoggerProvider.
func WithoutOTLP() Option {
	return func(o *loggingOptions) { o.noOTLP = true }
}

func newLoggingOptions(opts []Option) loggingOptions {
	var o loggingOptions
	for _, opt := range opts {
		opt(&o)
	}

	return o
}

// withOTLP tees the core with an OpenTelemetry bridge, unless WithoutOTLP
// or WithEventExporter was given. Without a provider the bridge resolves
// the global LoggerProvider lazily, so it is a no-op until SetupOTLP is
// called. The bridge keeps the strings of a record until it is exported:
// it gets copies of them (detachedCore).
func withOTLP(core zapcore.Core, scope string,
	o loggingOptions) zapcore.Core {

	switch {
	case o.noOTLP, o.exporter != nil:
		return core
	case o.provider == nil:
		return zapcore.NewTee(core,
			detachedCore{core: otelzap.NewCore(scope)})
	default:
		return zapcore.NewTee(core, detachedCore{core: otelzap.NewCore(scope,
			otelzap.WithLoggerProvider(o.provider))})
	}
}

// Copyright 2026 Sentinéz Labs.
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

// Package option holds the functional options shared by the edge chain
// handler and its chain nodes in internal/sentinezhttp/handlers.
package option

import (
	"io"

	"github.com/sentinez/pkg/szlog"
	"github.com/sentinez/pkg/szlog/szsdklog"
)

// Options is the resolved configuration of a chain node.
type Options struct {
	Named    string
	Level    szlog.Level
	Exporter *szsdklog.Exporter
	// LogWriter receives the JSON lines of the loggers, the stdout when
	// nil.
	LogWriter io.Writer
	// SecretKey is base64 encoded (SZ_SECRET_KEY).
	SecretKey string
}

// Option configures a chain node.
type Option interface {
	apply(*Options)
}

// New resolves opts on top of the defaults (edge service key as the log
// name, LevelInfo, no OTLP logger).
func New(opts ...Option) Options {
	o := Options{
		Level: szlog.LevelInfo,
	}
	for _, opt := range opts {
		opt.apply(&o)
	}

	return o
}

// Export returns the szlog option exporting records through Exporter;
// with a nil Exporter the records are not exported.
func (o Options) Export() szlog.Option {
	return o.Exporter.Option()
}

// LogOptions returns the szlog options of the loggers: where their
// records are exported and written.
func (o Options) LogOptions() []szlog.Option {
	if o.LogWriter == nil {
		return []szlog.Option{o.Export()}
	}

	return []szlog.Option{o.Export(), szlog.WithWriter(o.LogWriter)}
}

type namedOption string

func (n namedOption) apply(o *Options) {
	o.Named = string(n)
}

// WithNamed sets the logger name the node's records are written under.
func WithNamed(named string) Option {
	return namedOption(named)
}

type levelOption szlog.Level

func (l levelOption) apply(o *Options) {
	o.Level = szlog.Level(l)
}

// WithLevel sets the log level of the node.
func WithLevel(level szlog.Level) Option {
	return levelOption(level)
}

type exporterOption struct {
	exporter *szsdklog.Exporter
}

func (e exporterOption) apply(o *Options) {
	o.Exporter = e.exporter
}

// WithExporter exports the node's records through exporter.
func WithExporter(exporter *szsdklog.Exporter) Option {
	return exporterOption{exporter: exporter}
}

type logWriterOption struct {
	w io.Writer
}

func (l logWriterOption) apply(o *Options) {
	o.LogWriter = l.w
}

// WithLogWriter writes the JSON lines of the loggers to w instead of the
// stdout.
func WithLogWriter(w io.Writer) Option {
	return logWriterOption{w: w}
}

type secretKeyOption string

func (k secretKeyOption) apply(o *Options) {
	o.SecretKey = string(k)
}

func WithSecretKey(key string) Option {
	return secretKeyOption(key)
}

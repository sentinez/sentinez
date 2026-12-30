// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package szlog

import (
	"bytes"
	"slices"
	"strings"

	"go.uber.org/zap/zapcore"
)

// detachedCore hands core the events of the records, the object fields,
// encoded with copies of their strings: core keeps them past Write, as
// the OpenTelemetry bridge does until its batch is exported, while the
// caller may reuse their bytes once the call returns, e.g. those of a
// pooled event (see EventExporter). The other fields are not copied:
// the messages and the fields of the console loggers are not pooled.
type detachedCore struct {
	core zapcore.Core
}

var _ zapcore.Core = detachedCore{}

func (c detachedCore) Enabled(level zapcore.Level) bool {
	return c.core.Enabled(level)
}

func (c detachedCore) With(fields []zapcore.Field) zapcore.Core {
	return detachedCore{core: c.core.With(detachFields(fields))}
}

func (c detachedCore) Check(entry zapcore.Entry,
	ce *zapcore.CheckedEntry) *zapcore.CheckedEntry {

	if c.Enabled(entry.Level) {
		return ce.AddCore(entry, c)
	}

	return ce
}

func (c detachedCore) Write(entry zapcore.Entry,
	fields []zapcore.Field) error {

	return c.core.Write(entry, detachFields(fields))
}

func (c detachedCore) Sync() error {
	return c.core.Sync()
}

// detachFields returns fields with their objects encoded by
// detachedObject: a copy of fields when it has one, else fields.
func detachFields(fields []zapcore.Field) []zapcore.Field {
	var detached []zapcore.Field
	for i, f := range fields {
		m, ok := f.Interface.(zapcore.ObjectMarshaler)
		if f.Type != zapcore.ObjectMarshalerType || !ok {
			continue
		}
		if detached == nil {
			detached = slices.Clone(fields)
		}
		detached[i].Interface = detachedObject{m: m}
	}
	if detached == nil {
		return fields
	}

	return detached
}

// detachedObject encodes m with the strings copied.
type detachedObject struct {
	m zapcore.ObjectMarshaler
}

func (o detachedObject) MarshalLogObject(enc zapcore.ObjectEncoder) error {
	return o.m.MarshalLogObject(detachedEncoder{ObjectEncoder: enc})
}

// detachedEncoder an ObjectEncoder adding copies of the strings of the
// events, as marshalProto adds them: scalars, messages, and the lists
// and maps of valueOf; the byte strings are copied by the encoders.
type detachedEncoder struct {
	zapcore.ObjectEncoder
}

func (e detachedEncoder) AddString(key, value string) {
	e.ObjectEncoder.AddString(key, strings.Clone(value))
}

func (e detachedEncoder) AddObject(key string,
	m zapcore.ObjectMarshaler) error {

	return e.ObjectEncoder.AddObject(key, detachedObject{m: m})
}

func (e detachedEncoder) AddReflected(key string, value any) error {
	return e.ObjectEncoder.AddReflected(key, detachValue(value))
}

// detachValue v, a value of valueOf, with its strings and bytes copied:
// its lists in place, as valueOf builds them for each encoding; v itself
// when of another type.
func detachValue(v any) any {
	switch v := v.(type) {
	case string:
		return strings.Clone(v)
	case []byte:
		return bytes.Clone(v)
	case []any:
		for i, e := range v {
			v[i] = detachValue(e)
		}
		return v
	case map[string]any:
		detached := make(map[string]any, len(v))
		for k, e := range v {
			detached[strings.Clone(k)] = detachValue(e)
		}
		return detached
	default:
		return v
	}
}

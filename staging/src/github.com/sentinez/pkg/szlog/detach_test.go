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
	"io"
	"testing"
	"unsafe"

	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// eventValue the "value" of the event attribute of r.
func eventValue(t *testing.T, r sdklog.Record) string {
	t.Helper()

	var value string
	r.WalkAttributes(func(kv attribute.KeyValue) bool {
		if kv.Key != _loggingEvent {
			return true
		}
		for _, f := range kv.Value.AsMap() {
			if f.Key == "value" {
				value = f.Value.AsString()
			}
		}
		return false
	})

	return value
}

func TestLogCloserOTLPKeepsNoEventBytes(t *testing.T) {
	exp := &recordExporter{}
	// batched as in production: the record outlives Info
	processor := sdklog.NewBatchProcessor(exp)
	provider := sdklog.NewLoggerProvider(sdklog.WithProcessor(processor))

	// the bytes of a pooled event, reused once it is released
	buf := []byte("original")
	event := wrapperspb.String(unsafe.String(&buf[0], len(buf)))

	l := NewLogCloser("test", typepb.LogType_LOG_TYPE_HTTP_INGRESS,
		LevelInfo, WithOTLPProvider(provider))
	l.Info("hello", event, io.NopCloser(nil))
	copy(buf, "reusedXX")

	require.NoError(t, processor.ForceFlush(t.Context()))
	require.Len(t, exp.records, 1)
	assert.Equal(t, "original", eventValue(t, exp.records[0]))
}

func TestDetachValue(t *testing.T) {
	tests := []struct {
		name string
		give any
	}{
		{"string", "a"},
		{"list", []any{"a", int32(1), []any{"b"}}},
		{"map", map[string]any{"k": "a", "n": map[string]any{"m": "b"}}},
		{"other", int64(3)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.give, detachValue(tt.give))
		})
	}
}

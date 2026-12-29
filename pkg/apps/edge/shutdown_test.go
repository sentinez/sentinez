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

package edge

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/pkg/szlog"
	"github.com/sentinez/pkg/szlog/sdklog"
	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	szstdhttp "github.com/sentinez/sentinez/internal/szstd/http"
	"github.com/sentinez/sentinez/internal/szstd/http/memory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

// collector a gRPC server counting the calls it gets, an OTLP collector
// to the exporter; it returns its address.
func collector(t *testing.T) (string, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := grpc.NewServer(grpc.UnknownServiceHandler(
		func(_ any, stream grpc.ServerStream) error {
			if err := stream.RecvMsg(&emptypb.Empty{}); err != nil {
				return err
			}
			calls.Add(1)

			return stream.SendMsg(&emptypb.Empty{})
		}))

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(ln)
	}()
	t.Cleanup(func() {
		srv.Stop()
		<-done
	})

	return ln.Addr().String(), &calls
}

// newExporter an exporter to a collector, and the calls it got.
func newExporter(t *testing.T) (*sdklog.Exporter, *atomic.Int32) {
	t.Helper()
	addr, calls := collector(t)
	exporter, err := sdklog.New(&settingpb.Config{Env: map[string]string{
		settingpb.Sz_SZ_OTLP_EXTERNAL_URI.String(): "http://" + addr,
	}})
	require.NoError(t, err)

	return exporter, calls
}

// drainingServer logs a last request while it shuts down, then waits for
// the end of the context when stuck.
type drainingServer struct {
	szhttp.Server
	log   szlog.LogCloser
	stuck bool
}

func (s *drainingServer) Shutdown(ctx context.Context) error {
	event := &httppb.IngressEvent{Id: "last"}
	s.log.Info("http: request", event, nopCloser{})
	if s.stuck {
		<-ctx.Done()
	}

	return ctx.Err()
}

type nopCloser struct{}

func (nopCloser) Close() error { return nil }

// TestShutdown_ExportsTheLastRequests the events of the requests that end
// while the server stops are exported, also when the server uses all its
// time.
func TestShutdown_ExportsTheLastRequests(t *testing.T) {
	tests := []struct {
		name      string
		giveStuck bool
		wantErr   error
	}{
		{name: "server drained"},
		{name: "server stuck", giveStuck: true,
			wantErr: context.DeadlineExceeded},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			exporter, calls := newExporter(t)
			server := &drainingServer{stuck: tt.giveStuck,
				log: szlog.NewLogCloser("test",
					typepb.LogType_LOG_TYPE_HTTP_INGRESS,
					szlog.LevelInfo, exporter.Option())}
			s := &SentinezEdgeServer{
				engine:      szstdhttp.Engine{Server: server},
				memstore:    &memory.Memory{},
				logExporter: exporter,
			}

			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			err := s.Shutdown(ctx)

			assert.True(t, errors.Is(err, tt.wantErr), "got %v", err)
			assert.Equal(t, int32(1), calls.Load())
		})
	}
}

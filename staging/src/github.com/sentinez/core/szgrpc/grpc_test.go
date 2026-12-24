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

package szgrpc

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

// newHealthServer serves the health service, and returns a client of it.
func newHealthServer(t *testing.T) (*Server, *grpc.ClientConn) {
	t.Helper()
	s := New()
	healthpb.RegisterHealthServer(s.AsServer(), health.NewServer())

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = s.AsServer().Serve(ln)
	}()
	t.Cleanup(func() {
		s.AsServer().Stop()
		<-done
	})

	conn, err := grpc.NewClient(ln.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	return s, conn
}

// stall opens a unary call and never sends its message.
func stall(t *testing.T, conn *grpc.ClientConn) {
	t.Helper()
	_, err := conn.NewStream(t.Context(),
		&grpc.StreamDesc{ClientStreams: true},
		healthpb.Health_Check_FullMethodName)
	require.NoError(t, err)

	// the server has the call once it answers one sent after it on the
	// same connection
	_, err = healthpb.NewHealthClient(conn).Check(t.Context(),
		&healthpb.HealthCheckRequest{})
	require.NoError(t, err)
}

func TestShutdown(t *testing.T) {
	tests := []struct {
		name      string
		giveStall bool
		wantErr   error
	}{
		{name: "idle"},
		{name: "stalled call", giveStall: true,
			wantErr: context.DeadlineExceeded},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, conn := newHealthServer(t)
			if tt.giveStall {
				stall(t, conn)
			}

			ctx, cancel := context.WithTimeout(t.Context(),
				200*time.Millisecond)
			defer cancel()
			errs := make(chan error, 1)
			go func() { errs <- s.Shutdown(ctx) }()

			select {
			case err := <-errs:
				assert.ErrorIs(t, err, tt.wantErr)
			case <-time.After(5 * time.Second):
				t.Fatal("Shutdown still blocked")
			}
		})
	}
}

// Copyright 2026 Duc-Hung Ho.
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

package clients

import (
	"context"
	"net"
	"testing"

	"github.com/sentinez/controlplane/pkg/identity"
	"github.com/sentinez/core/szgrpc/client/connection"
	"github.com/sentinez/core/szgrpc/client/connection/connectiontest"
	shellpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/shell/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
)

type fakeShell struct{ shellpb.ShellServiceServer }

func (fakeShell) ListNodes(context.Context, *shellpb.ListNodesRequest,
) (*shellpb.ListNodesResponse, error) {
	return &shellpb.ListNodesResponse{
		Nodes: []*shellpb.Node{{Name: "edge-1"}}}, nil
}

// serveShell serves fakeShell with the certificate name of ca.
func serveShell(t *testing.T, ca *connectiontest.CA, name string) string {
	t.Helper()

	opts, err := ca.Issue(t, name).ServerOptions()
	require.NoError(t, err)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	srv := grpc.NewServer(opts...)
	shellpb.RegisterShellServiceServer(srv, fakeShell{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(ln)
	}()
	t.Cleanup(func() {
		srv.Stop()
		<-done
	})

	return "https://" + ln.Addr().String()
}

func TestDialShell(t *testing.T) {
	ca := connectiontest.NewCA(t)
	mine := ca.Issue(t, identity.APIServer)

	tests := []struct {
		name, giveServer string
		wantErr          bool
	}{
		{"szshell", identity.Shell, false},
		{"another service", identity.Edge, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, err := DialShell(serveShell(t, ca, tt.giveServer), mine)
			require.NoError(t, err)

			resp, err := client.ListNodes(t.Context(),
				&shellpb.ListNodesRequest{})
			require.Equal(t, tt.wantErr, err != nil, "%v", err)
			if !tt.wantErr {
				assert.Equal(t, "edge-1", resp.GetNodes()[0].GetName())
			}
		})
	}

	_, err := DialShell("https://127.0.0.1:9006", connection.TLS{})
	assert.Error(t, err, "https without a certificate")
}

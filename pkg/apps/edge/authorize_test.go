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

package edge

import (
	"net"
	"testing"

	"github.com/sentinez/controlplane/pkg/identity"
	"github.com/sentinez/core/szgrpc"
	"github.com/sentinez/core/szgrpc/client/connection"
	"github.com/sentinez/core/szgrpc/client/connection/connectiontest"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/sentinez/sentinez/pkg/interceptor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

func grpcConf(addr string, tls connection.TLS) *settingpb.Config {
	return &settingpb.Config{Env: map[string]string{
		settingpb.Sz_SZ_EDGE_GRPC_ADDRESS.String(): addr,
		settingpb.Sz_SZ_TLS_CA.String():            tls.CAFile,
		settingpb.Sz_SZ_TLS_CERT.String():          tls.CertFile,
		settingpb.Sz_SZ_TLS_KEY.String():           tls.KeyFile,
	}}
}

func TestGrpcAddress(t *testing.T) {
	tls := connection.TLS{CAFile: "ca", CertFile: "cert", KeyFile: "key"}

	tests := []struct {
		name    string
		give    string
		giveTLS connection.TLS
		want    string
		wantErr bool
	}{
		{name: "default", want: defaults.EdgeAddress},
		{name: "loopback", give: "127.0.0.1:9", want: "127.0.0.1:9"},
		{name: "loopback v6", give: "[::1]:9", want: "[::1]:9"},
		{name: "every interface", give: "0.0.0.0:9", wantErr: true},
		{name: "no host", give: ":9", wantErr: true},
		{name: "a name", give: "edge.internal:9", wantErr: true},
		{name: "no port", give: "127.0.0.1", wantErr: true},
		{name: "off loopback with tls", give: "0.0.0.0:9", giveTLS: tls,
			want: "0.0.0.0:9"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := grpcAddress(grpcConf(tt.give, tt.giveTLS))

			require.Equal(t, tt.wantErr, err != nil, "%v", err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// openService answers every call.
type openService struct {
	edgepb.UnimplementedSentinezEdgeServiceServer
}

// serveOpen serves openService as the edge of conf and returns its address.
func serveOpen(t *testing.T, conf *settingpb.Config) string {
	t.Helper()

	opts, err := interceptor.CertificateOptions(conf, authorizeCtl)
	require.NoError(t, err)
	srv := szgrpc.New(opts...)
	edgepb.RegisterSentinezEdgeServiceServer(srv.AsServer(), openService{})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.AsServer().Serve(ln)
	}()
	t.Cleanup(func() { srv.AsServer().Stop(); <-done })

	return ln.Addr().String()
}

// callCodes the codes of Status and ListSettings with creds; reaching the
// handler is UNIMPLEMENTED.
func callCodes(t *testing.T, addr string,
	creds credentials.TransportCredentials) [2]codes.Code {
	t.Helper()

	conn, err := connection.ConnWith(addr,
		grpc.WithTransportCredentials(creds))
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()

	cl := edgepb.NewSentinezEdgeServiceClient(conn)
	_, errStatus := cl.Status(t.Context(), &edgepb.StatusRequest{})
	_, errList := cl.ListSettings(t.Context(), &edgepb.ListSettingsRequest{})

	return [2]codes.Code{status.Code(errStatus), status.Code(errList)}
}

func clientCreds(t *testing.T,
	tls connection.TLS) credentials.TransportCredentials {
	t.Helper()

	creds, err := tls.ClientCredentials("localhost")
	require.NoError(t, err)

	return creds
}

func TestAuthorizeCtl(t *testing.T) {
	const (
		reached = codes.Unimplemented
		denied  = codes.PermissionDenied
		down    = codes.Unavailable
	)
	ca := connectiontest.NewCA(t)
	addr := serveOpen(t, grpcConf("", ca.Issue(t, identity.Edge)))
	credsOf := func(tls connection.TLS) credentials.TransportCredentials {
		return clientCreds(t, tls)
	}

	tests := []struct {
		name string
		give credentials.TransportCredentials
		want [2]codes.Code
	}{
		{"szctl", credsOf(ca.Issue(t, identity.Ctl)),
			[2]codes.Code{reached, reached}},
		{"szshell", credsOf(ca.Issue(t, identity.Shell)),
			[2]codes.Code{reached, reached}},
		{"another service", credsOf(ca.Issue(t, identity.Edge)),
			[2]codes.Code{reached, denied}},
		{"another ca", credsOf(
			connectiontest.NewCA(t).Issue(t, identity.Ctl)),
			[2]codes.Code{down, down}},
		{"plaintext", insecure.NewCredentials(),
			[2]codes.Code{down, down}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, callCodes(t, addr, tt.give))
		})
	}
}

func TestWithoutTLS(t *testing.T) {
	addr := serveOpen(t, grpcConf("", connection.TLS{}))

	assert.Equal(t, [2]codes.Code{codes.Unimplemented, codes.Unimplemented},
		callCodes(t, addr, insecure.NewCredentials()))
}

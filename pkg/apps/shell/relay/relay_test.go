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

package relay

import (
	"context"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/sentinez/core/szgrpc/client/connection"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	_testAddr = netip.MustParseAddr("127.9.8.6")
	_loopback = netip.MustParsePrefix("127.0.0.0/8")
)

// fakeEdge answers the calls that change nothing; another one would panic.
type fakeEdge struct {
	edgepb.SentinezEdgeServiceClient
}

func (fakeEdge) Status(context.Context, *edgepb.StatusRequest,
	...grpc.CallOption) (*edgepb.StatusResponse, error) {
	return &edgepb.StatusResponse{Node: "edge-1"}, nil
}

func (fakeEdge) ListSettings(context.Context, *edgepb.ListSettingsRequest,
	...grpc.CallOption) (*edgepb.ListSettingsResponse, error) {
	return &edgepb.ListSettingsResponse{}, nil
}

func (fakeEdge) GetSetting(context.Context, *edgepb.GetSettingRequest,
	...grpc.CallOption) (*edgepb.GetSettingResponse, error) {
	return nil, status.Error(codes.NotFound, "no setting")
}

func (fakeEdge) PutSetting(context.Context, *edgepb.PutSettingRequest,
	...grpc.CallOption) (*edgepb.PutSettingResponse, error) {
	return &edgepb.PutSettingResponse{}, nil
}

func startRelay(t *testing.T, subnet netip.Prefix, http string) {
	t.Helper()

	r, err := Listen(t.Context(), _testAddr, subnet,
		Target{Edge: fakeEdge{}, HTTP: http})
	require.NoError(t, err)
	t.Cleanup(r.Close)
}

func dialRelay(t *testing.T) edgepb.SentinezEdgeServiceClient {
	t.Helper()

	conn, err := connection.Conn(
		netip.AddrPortFrom(_testAddr, GRPCPort).String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	return edgepb.NewSentinezEdgeServiceClient(conn)
}

func TestReader(t *testing.T) {
	startRelay(t, _loopback, "")
	edge := dialRelay(t)

	st, err := edge.Status(t.Context(), &edgepb.StatusRequest{})
	require.NoError(t, err)
	assert.Equal(t, "edge-1", st.GetNode())

	_, err = edge.ListSettings(t.Context(), &edgepb.ListSettingsRequest{})
	require.NoError(t, err)

	_, err = edge.GetSetting(t.Context(),
		&edgepb.GetSettingRequest{Resource: "a"})
	assert.Equal(t, codes.NotFound, status.Code(err))

	_, err = edge.PutSetting(t.Context(),
		&edgepb.PutSettingRequest{DryRun: true})
	require.NoError(t, err)

	_, err = edge.PutSetting(t.Context(), &edgepb.PutSettingRequest{})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	_, err = edge.DeleteSetting(t.Context(),
		&edgepb.DeleteSettingRequest{ResourceId: "a"})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

func TestReader_OtherSubnet(t *testing.T) {
	startRelay(t, netip.MustParsePrefix("10.0.0.0/8"), "")

	_, err := dialRelay(t).Status(t.Context(), &edgepb.StatusRequest{})
	assert.Equal(t, codes.Unavailable, status.Code(err))
}

// echoServer sends back what it receives, once the client sent it all.
func echoServer(t *testing.T) string {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			data, _ := io.ReadAll(conn)
			_, _ = conn.Write(data)
			_ = conn.Close()
		}
	}()

	return ln.Addr().String()
}

func TestTunnel(t *testing.T) {
	startRelay(t, _loopback, echoServer(t))

	// more than the slots: each connection gives its own back
	for range _maxTunnels + 1 {
		conn, err := net.DialTCP("tcp", nil, net.TCPAddrFromAddrPort(
			netip.AddrPortFrom(_testAddr, HTTPSPort)))
		require.NoError(t, err)
		require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

		_, err = conn.Write([]byte("hello"))
		require.NoError(t, err)
		require.NoError(t, conn.CloseWrite())

		got, err := io.ReadAll(conn)
		require.NoError(t, err)
		assert.Equal(t, "hello", string(got))
		require.NoError(t, conn.Close())
	}
}

func TestClose_CutsTunnel(t *testing.T) {
	r, err := Listen(t.Context(), _testAddr, _loopback,
		Target{Edge: fakeEdge{}, HTTP: echoServer(t)})
	require.NoError(t, err)

	conn, err := net.Dial("tcp",
		netip.AddrPortFrom(_testAddr, HTTPSPort).String())
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	_, err = conn.Write([]byte("open"))
	require.NoError(t, err)

	r.Close()

	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))
	_, err = conn.Read(make([]byte, 1))
	require.Error(t, err)
	assert.NotErrorIs(t, err, context.DeadlineExceeded)
}

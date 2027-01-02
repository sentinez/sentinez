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

package dataplane

import (
	"bytes"
	"context"
	"encoding/base64"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/sentinez/common/szconfig"
	"github.com/sentinez/common/szlog"
	sztoken "github.com/sentinez/common/szsecurity/token"
	"github.com/sentinez/controlplane/pkg/clients"
	"github.com/sentinez/core/szgrpc/client/connection"
	dataplanepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/dataplane/v1"
	transportpb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/transport/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmztransport"
	"github.com/sentinez/sentinez/pkg/interceptor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// serve the service of m as Server does, but without a kernel.
func serve(t *testing.T, m *meter) string {
	t.Helper()

	szconfig.SetEnv(settingpb.Sz_SZ_SERVICE_KEY,
		base64.StdEncoding.EncodeToString([]byte("service-secret")))

	s, err := New(&settingpb.Config{}, interceptor.ServiceOptions())
	require.NoError(t, err)
	dataplanepb.RegisterDataPlaneServiceServer(
		s.grpc.AsServer(), &service{
			meter: m, firewall: newTestFirewall().firewall})

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	done := make(chan error, 1)
	go func() { done <- s.grpc.AsServer().Serve(lis) }()

	t.Cleanup(func() {
		// although an edge may still have its call open
		assert.NoError(t, s.Stop(context.Background()))
		assert.NoError(t, <-done)
	})

	return lis.Addr().String()
}

// call opens TrackConnections with token.
func call(t *testing.T, addr, token string,
) dataplanepb.DataPlaneService_TrackConnectionsClient {
	t.Helper()

	client, conn, err := clients.DialDataPlane(addr, connection.TLS{}, token)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	stream, err := client.TrackConnections(context.Background())
	require.NoError(t, err)

	return stream
}

func connectionOf(resourceId string, port uint32) *dataplanepb.Connection {
	return &dataplanepb.Connection{
		// 16 bytes, as net.TCPAddr may have an IPv4
		ClientIp: net.ParseIP("203.0.113.2"), ClientPort: port,
		Protocol:   transportpb.Protocol_PROTOCOL_TCP,
		ResourceId: resourceId, TenantId: "tnt_1", ConnectionId: 1,
	}
}

func TestTrackConnections(t *testing.T) {
	noId := connectionOf("rsc_shop", 1001)
	noId.ConnectionId = 0

	m, table, _ := newTestMeter()
	addr := serve(t, m)
	token, err := sztoken.ServiceTokenGenerator("edge-1", time.Hour)
	require.NoError(t, err)

	stream := call(t, addr, token)
	require.NoError(t, stream.Send(&dataplanepb.TrackConnectionsRequest{
		Connections: []*dataplanepb.Connection{
			connectionOf("", 1000), // skipped
			connectionOf("rsc_shop", 70000),
			noId,
			connectionOf("rsc_shop", 1000),
		}}))
	_, err = stream.CloseAndRecv()
	require.NoError(t, err)

	assert.Len(t, table.flows, 1)
	assert.Contains(t, table.flows, _first)
	assert.Equal(t, _shop, m.flows[_first].conn.owner)
}

// An edge tells in one message that a connection closed and that another has
// its address.
func TestTrackConnectionsEndsClosed(t *testing.T) {
	m, _, _ := newTestMeter()
	s := &service{meter: m}
	next := connectionOf("rsc_shop", 1000)
	next.ConnectionId = 2

	s.read(&dataplanepb.TrackConnectionsRequest{
		Connections: []*dataplanepb.Connection{
			connectionOf("rsc_shop", 1000), connectionOf("rsc_shop", 1001)}})
	s.read(&dataplanepb.TrackConnectionsRequest{
		Connections:         []*dataplanepb.Connection{next},
		ClosedConnectionIds: []uint64{1, 9}})

	assert.False(t, m.conns[1].ended.IsZero())
	assert.Same(t, m.conns[2], m.flows[_first].conn)
	assert.True(t, m.conns[2].ended.IsZero())
}

func TestTrackConnectionsRefusesOthers(t *testing.T) {
	for _, token := range []string{"", "not-a-token"} {
		t.Run(token, func(t *testing.T) {
			m, table, _ := newTestMeter()

			stream := call(t, serve(t, m), token)
			_ = stream.Send(&dataplanepb.TrackConnectionsRequest{
				Connections: []*dataplanepb.Connection{
					connectionOf("rsc_shop", 1000),
				}})
			_, err := stream.CloseAndRecv()

			assert.Equal(t, codes.Unauthenticated, status.Code(err))
			assert.Empty(t, table.flows)
		})
	}
}

// userToken of a user, whatever its role.
func userToken(t *testing.T) string {
	t.Helper()

	szconfig.SetEnv(settingpb.Sz_SZ_SECRET_KEY,
		base64.StdEncoding.EncodeToString([]byte("user-secret")))

	token, err := sztoken.TokenGenerator(&typepb.Context{
		Name: _operator, UserId: "user_1",
		ExpireAt: timestamppb.New(time.Now().Add(time.Hour)),
	})
	require.NoError(t, err)

	return token
}

// serviceToken of the service name, once serve has set the key.
func serviceToken(t *testing.T, name string) string {
	t.Helper()

	token, err := sztoken.ServiceTokenGenerator(name, time.Hour)
	require.NoError(t, err)

	return token
}

func TestBlockIP(t *testing.T) {
	m, _, _ := newTestMeter()
	addr := serve(t, m)
	client, conn, err := clients.DialDataPlane(addr,
		connection.TLS{}, serviceToken(t, _operator))
	require.NoError(t, err)
	defer func() { assert.NoError(t, conn.Close()) }()

	ctx := t.Context()
	_, err = client.BlockIP(ctx, &dataplanepb.BlockIPRequest{
		Cidr: "198.51.100.2", DurationSeconds: 60, Reason: "abuse"})
	require.NoError(t, err)

	list, err := client.ListBlockedIPs(ctx,
		&dataplanepb.ListBlockedIPsRequest{})
	require.NoError(t, err)
	require.Len(t, list.GetBlocks(), 1)
	got := list.GetBlocks()[0]
	assert.Equal(t, "198.51.100.2/32", got.GetCidr())
	assert.Equal(t, "abuse", got.GetReason())
	assert.Equal(t, _operator, got.GetBy())
	assert.EqualValues(t, 60_000, got.GetUntil()-got.GetSince())

	unblock := &dataplanepb.UnblockIPRequest{Cidr: "198.51.100.2"}
	_, err = client.UnblockIP(ctx, unblock)
	require.NoError(t, err)
	_, err = client.UnblockIP(ctx, unblock)
	assert.Equal(t, codes.NotFound, status.Code(err))
}

// blockCode the code BlockIP answers req with.
func blockCode(t *testing.T, addr, token string,
	req *dataplanepb.BlockIPRequest) codes.Code {
	t.Helper()

	client, conn, err := clients.DialDataPlane(addr, connection.TLS{}, token)
	require.NoError(t, err)
	defer func() { assert.NoError(t, conn.Close()) }()

	_, err = client.BlockIP(t.Context(), req)

	return status.Code(err)
}

func TestBlockIPRefuses(t *testing.T) {
	m, _, _ := newTestMeter()
	addr := serve(t, m)
	operator := serviceToken(t, _operator)

	tests := []struct {
		name      string
		giveToken string
		give      *dataplanepb.BlockIPRequest
		want      codes.Code
	}{
		{"no token", "", &dataplanepb.BlockIPRequest{Cidr: "198.51.100.2"},
			codes.Unauthenticated},
		{"an edge", serviceToken(t, "edge-1"),
			&dataplanepb.BlockIPRequest{Cidr: "198.51.100.2"},
			codes.PermissionDenied},
		{"a user", userToken(t),
			&dataplanepb.BlockIPRequest{Cidr: "198.51.100.2"},
			codes.PermissionDenied},
		{"not a network", operator, &dataplanepb.BlockIPRequest{Cidr: "shop"},
			codes.InvalidArgument},
		{"everyone", operator, &dataplanepb.BlockIPRequest{Cidr: "0.0.0.0/0"},
			codes.InvalidArgument},
		{"negative duration", operator, &dataplanepb.BlockIPRequest{
			Cidr: "198.51.100.2", DurationSeconds: -1},
			codes.InvalidArgument},
		{"long reason", operator, &dataplanepb.BlockIPRequest{
			Cidr: "198.51.100.2", Reason: strings.Repeat("a", 257)},
			codes.InvalidArgument},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, blockCode(t, addr, tt.giveToken, tt.give))
		})
	}
}

// an edge neither lifts a block nor reads them.
func TestFirewallRefusesEdges(t *testing.T) {
	m, _, _ := newTestMeter()
	addr := serve(t, m)
	client, conn, err := clients.DialDataPlane(addr,
		connection.TLS{}, serviceToken(t, "edge-1"))
	require.NoError(t, err)
	defer func() { assert.NoError(t, conn.Close()) }()

	_, err = client.UnblockIP(t.Context(),
		&dataplanepb.UnblockIPRequest{Cidr: "198.51.100.2"})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	_, err = client.ListBlockedIPs(t.Context(),
		&dataplanepb.ListBlockedIPsRequest{})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

// a user, who reaches nothing else, may ask whether the dataplane runs.
func TestStatusOfUser(t *testing.T) {
	m, _, _ := newTestMeter()
	client, conn, err := clients.DialDataPlane(serve(t, m),
		connection.TLS{}, userToken(t))
	require.NoError(t, err)
	defer func() { assert.NoError(t, conn.Close()) }()

	_, err = client.Status(t.Context(), &dataplanepb.StatusRequest{})

	assert.NoError(t, err)
}

func TestStopEndsOpenCalls(t *testing.T) {
	m, _, _ := newTestMeter()
	addr := serve(t, m)
	token, err := sztoken.ServiceTokenGenerator("edge-1", time.Hour)
	require.NoError(t, err)

	// left open: the cleanup of serve would hang
	require.NoError(t, call(t, addr, token).Send(
		&dataplanepb.TrackConnectionsRequest{}))
}

// fakeCounters no packet was lost.
type fakeCounters struct{}

func (fakeCounters) Dropped() (dmztransport.Counter, error) {
	return dmztransport.Counter{}, nil
}

func (fakeCounters) Untracked() (dmztransport.Counter, error) {
	return dmztransport.Counter{}, nil
}

func TestReporterReportsLastPeriodOnStop(t *testing.T) {
	m, table, _ := newTestMeter()
	require.NoError(t, m.track(1, _first, _shop))
	table.carry(_first, 10, 100)

	var out bytes.Buffer
	ctx, cancel := context.WithCancel(context.Background())
	r := &reporter{
		meter:    m,
		counters: fakeCounters{}, node: "node-1", from: m.now(),
		log: szlog.NewLog("test", typepb.LogType_LOG_TYPE_BANDWIDTH,
			szlog.LevelInfo, szlog.WithoutOTLP(), szlog.WithWriter(&out)),
		cancel: cancel, done: make(chan struct{}),
	}
	go r.run(ctx)
	r.stop()

	line := strings.ReplaceAll(out.String(), " ", "")
	for _, want := range []string{"rsc_shop", "tnt_1", "node-1", "tcp",
		"bwevt_"} {
		assert.Contains(t, line, want)
	}
}

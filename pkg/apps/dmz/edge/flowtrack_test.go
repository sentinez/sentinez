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
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"github.com/sentinez/core/szgrpc/client/connection"
	dataplanepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/dataplane/v1"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	transportpb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/transport/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/pkg/network"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const (
	_soon = 5 * time.Second
	_tick = 5 * time.Millisecond
)

// fakeDataplane a dataplane keeping the connections of each call.
type fakeDataplane struct {
	dataplanepb.UnimplementedDataPlaneServiceServer

	mu    sync.Mutex
	calls [][]*dataplanepb.Connection
	// hangUp ends the calls after each message
	hangUp bool
}

func (*fakeDataplane) Status(context.Context, *dataplanepb.StatusRequest,
) (*dataplanepb.StatusResponse, error) {
	return &dataplanepb.StatusResponse{}, nil
}

func (f *fakeDataplane) TrackConnections(stream grpc.ClientStreamingServer[
	dataplanepb.TrackConnectionsRequest,
	dataplanepb.TrackConnectionsResponse]) error {
	f.mu.Lock()
	call := len(f.calls)
	f.calls = append(f.calls, nil)
	f.mu.Unlock()

	for {
		req, err := stream.Recv()
		if errors.Is(err, io.EOF) || err != nil {
			return err
		}

		f.mu.Lock()
		f.calls[call] = append(f.calls[call], req.GetConnections()...)
		hangUp := f.hangUp
		f.hangUp = false
		f.mu.Unlock()

		if hangUp {
			return errors.New("restarting")
		}
	}
}

// told the connections of the call of index.
func (f *fakeDataplane) told(index int) []*dataplanepb.Connection {
	f.mu.Lock()
	defer f.mu.Unlock()

	if index >= len(f.calls) {
		return nil
	}

	return f.calls[index]
}

// settingOf every namespace but "local" has a resource.
func settingOf(ns string) (*edgepb.Setting, error) {
	st := &edgepb.Setting{
		Metadata: &edgepb.Metadata{TenantId: "tnt_1"},
		Ingress:  &edgepb.Ingress{Resource: &edgepb.Resource{}},
	}
	if ns != "local" {
		st.Ingress.Resource.Id = "rsc_" + ns
	}

	return st, nil
}

// trackerOf a tracker telling f.
func trackerOf(t *testing.T, f *fakeDataplane) *flowTracker {
	t.Helper()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	srv := grpc.NewServer()
	dataplanepb.RegisterDataPlaneServiceServer(srv, f)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient(lis.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)

	tracker := startFlowTracker(
		dataplanepb.NewDataPlaneServiceClient(conn), settingOf)
	tracker.conn = conn
	t.Cleanup(func() { assert.NoError(t, tracker.close()) })

	return tracker
}

func openOf(tracker *flowTracker) int {
	tracker.mu.Lock()
	defer tracker.mu.Unlock()

	return len(tracker.open)
}

// tlsOf the TLS of the edge for _testDomain, telling tracker.
func tlsOf(t *testing.T, tracker *flowTracker) *tls.Config {
	t.Helper()

	cert, _ := issued(t, _testDomain)
	domains := servedCert(cert)
	domains.accepted = tracker.terminated

	conf, err := newTLSConfig("", "", domains)
	require.NoError(t, err)

	return conf
}

func clientTLS(protos ...string) *tls.Config {
	return &tls.Config{ServerName: _testDomain, NextProtos: protos,
		InsecureSkipVerify: true} //nolint:gosec // self-signed test cert
}

// assertTold checks that f was told the one connection of local, and
// tracker forgets it once closeConn ran.
func assertTold(t *testing.T, f *fakeDataplane, tracker *flowTracker,
	local net.Addr, closeConn func()) {
	t.Helper()

	require.Eventually(t, func() bool { return len(f.told(0)) == 1 },
		_soon, _tick)

	c := f.told(0)[0]
	assert.Equal(t, "rsc_"+_testDomain, c.GetResourceId())
	assert.Equal(t, "tnt_1", c.GetTenantId())
	assert.True(t, net.IP(c.GetClientIp()).Equal(net.IPv4(127, 0, 0, 1)))

	want, port := transportpb.Protocol_PROTOCOL_TCP, 0
	switch a := local.(type) {
	case *net.TCPAddr:
		port = a.Port
	case *net.UDPAddr:
		want, port = transportpb.Protocol_PROTOCOL_QUIC, a.Port
	}

	assert.Equal(t, want, c.GetProtocol())
	assert.EqualValues(t, port, c.GetClientPort())
	assert.Equal(t, 1, openOf(tracker), "still open")

	closeConn()
	assert.Eventually(t, func() bool { return openOf(tracker) == 0 },
		_soon, _tick)
}

func TestFlowTrackerTellsTCP(t *testing.T) {
	f := &fakeDataplane{}
	tracker := trackerOf(t, f)
	conf := tlsOf(t, tracker)

	lis, err := network.StdListen("127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = lis.Close() })

	go func() {
		conn, err := lis.Accept()
		if err != nil {
			return
		}

		// until the client closes
		_, _ = io.Copy(io.Discard, tls.Server(conn, conf))
		_ = conn.Close()
	}()

	conn, err := tls.Dial("tcp", lis.Addr().String(), clientTLS())
	require.NoError(t, err)

	assertTold(t, f, tracker, conn.LocalAddr(), func() { _ = conn.Close() })
}

func TestFlowTrackerTellsQUIC(t *testing.T) {
	f := &fakeDataplane{}
	tracker := trackerOf(t, f)

	lis, err := network.QuicListen("127.0.0.1:0",
		network.WithTLSConfig(tlsOf(t, tracker)))
	require.NoError(t, err)
	t.Cleanup(func() { _ = lis.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), _soon)
	defer cancel()

	pc, err := net.ListenUDP("udp",
		&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	defer func() { _ = pc.Close() }()

	conn, err := quic.Dial(ctx, pc, lis.Addr(),
		clientTLS(http3.NextProtoH3), nil)
	require.NoError(t, err)

	server, err := lis.Accept(ctx)
	require.NoError(t, err)
	<-server.HandshakeComplete()

	assertTold(t, f, tracker, pc.LocalAddr(),
		func() { _ = conn.CloseWithError(0, "") })
}

func TestFlowTrackerTellsPassthrough(t *testing.T) {
	f := &fakeDataplane{}
	tracker := trackerOf(t, f)

	cert, _ := issued(t, _testDomain)
	upstream, err := tls.Listen("tcp", "127.0.0.1:0",
		&tls.Config{Certificates: []tls.Certificate{*cert}})
	require.NoError(t, err)
	t.Cleanup(func() { _ = upstream.Close() })

	go func() {
		conn, err := upstream.Accept()
		if err != nil {
			return
		}

		_, _ = io.Copy(io.Discard, conn)
		_ = conn.Close()
	}()

	lis, err := network.StdListen("127.0.0.1:0",
		network.WithPassthrough(func(string) ([]string, bool) {
			return []string{upstream.Addr().String()}, true
		}),
		network.WithOnPassthrough(tracker.passed))
	require.NoError(t, err)
	t.Cleanup(func() { _ = lis.Close() })

	conn, err := tls.Dial("tcp", lis.Addr().String(), clientTLS())
	require.NoError(t, err)

	assertTold(t, f, tracker, conn.LocalAddr(), func() { _ = conn.Close() })
}

// connect tells tracker a connection of port, and returns it.
func connect(tracker *flowTracker, port int) *dataplanepb.Connection {
	c := tracker.connection("shop",
		&net.TCPAddr{IP: net.IPv4(203, 0, 113, 2), Port: port})
	tracker.add(c)

	return c
}

// A dataplane that restarted is told the open connections again, not those
// closed since.
func TestFlowTrackerTellsAgain(t *testing.T) {
	f := &fakeDataplane{}
	tracker := trackerOf(t, f)

	closed := connect(tracker, 1)
	connect(tracker, 2)
	require.Eventually(t, func() bool { return len(f.told(0)) == 2 },
		_soon, _tick)

	tracker.remove(closed)
	f.mu.Lock()
	f.hangUp = true
	f.mu.Unlock()
	connect(tracker, 3)

	require.Eventually(t, func() bool { return len(f.told(1)) == 2 },
		_soon, _tick)

	var ports []uint32
	for _, c := range f.told(1) {
		ports = append(ports, c.GetClientPort())
	}

	assert.ElementsMatch(t, []uint32{2, 3}, ports)
}

// Without a dataplane the connections go on, and the backlog is bounded.
func TestFlowTrackerBoundsBacklog(t *testing.T) {
	tracker := &flowTracker{setting: settingOf,
		open: make(map[*dataplanepb.Connection]struct{}),
		wake: make(chan struct{}, 1)}

	for port := range _trackBacklog + 10 {
		connect(tracker, port+1)
	}

	assert.Len(t, tracker.fresh, _trackBacklog)
	assert.Len(t, tracker.take(false), _trackBacklog+10, "all the open ones")
	assert.Empty(t, tracker.take(false))
}

func TestFlowTrackerSkipsNoResource(t *testing.T) {
	tracker := &flowTracker{setting: settingOf}

	assert.Nil(t, tracker.connection("local", &net.TCPAddr{Port: 1}))
	assert.Nil(t, tracker.connection("shop", &net.UnixAddr{}))
}

func TestFlowTrackerOff(t *testing.T) {
	tracker, err := newFlowTracker(&settingpb.Config{}, settingOf)

	require.NoError(t, err)
	require.Nil(t, tracker)
	assert.NotPanics(t, func() {
		tracker.terminated("shop", &tls.ClientHelloInfo{})
		tracker.passed("shop", nil)
	})
	assert.NoError(t, tracker.close())
}

func TestDataplaneAddr(t *testing.T) {
	files := connection.TLS{CAFile: "ca", CertFile: "cert", KeyFile: "key"}

	tests := []struct {
		name      string
		giveURI   string
		giveFiles connection.TLS
		wantTLS   connection.TLS
		wantErr   bool
	}{
		{name: "plaintext", giveURI: "http://dp:9001", giveFiles: files},
		{name: "tls", giveURI: "https://dp:9001", giveFiles: files,
			wantTLS: files},
		{name: "tls without files", giveURI: "https://dp:9001",
			wantErr: true},
		{name: "another scheme", giveURI: "kafka://dp:9001", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			host, got, err := dataplaneAddr(tt.giveURI, tt.giveFiles)

			require.Equal(t, tt.wantErr, err != nil, "%v", err)
			assert.Equal(t, tt.wantTLS, got)
			if !tt.wantErr {
				assert.Equal(t, "dp:9001", host)
			}
		})
	}
}

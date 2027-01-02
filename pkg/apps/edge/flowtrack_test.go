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
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"github.com/sentinez/core/szgrpc/client/connection/connectiontest"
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
	// closed the ids told closed, in all the calls
	closed []uint64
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
		if err != nil {
			return err
		}

		f.mu.Lock()
		f.calls[call] = append(f.calls[call], req.GetConnections()...)
		f.closed = append(f.closed, req.GetClosedConnectionIds()...)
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

// ended the ids of the connections told closed.
func (f *fakeDataplane) ended() []uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.closed)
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

const _testDomain = "tls.example.com"

// issued a certificate of domain from a throwaway CA.
func issued(t *testing.T, domain string) tls.Certificate {
	t.Helper()

	files := connectiontest.NewCA(t).Issue(t, domain)
	cert, err := tls.LoadX509KeyPair(files.CertFile, files.KeyFile)
	require.NoError(t, err)

	return cert
}

// tlsOf a TLS for _testDomain telling tracker each hello, as the one of
// dmzproxy.Proxy does.
func tlsOf(t *testing.T, tracker *flowTracker) *tls.Config {
	t.Helper()

	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{issued(t, _testDomain)},
		GetConfigForClient: func(chi *tls.ClientHelloInfo) (*tls.Config,
			error) {
			tracker.follow(_testDomain, network.HelloConn(chi))

			return nil, nil
		},
	}
}

func clientTLS(protos ...string) *tls.Config {
	return &tls.Config{ServerName: _testDomain, NextProtos: protos,
		InsecureSkipVerify: true} //nolint:gosec // self-signed test cert
}

// assertTold checks that f was told the one connection of local, and its end
// once closeConn ran, when tracker forgets it.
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
	assert.Empty(t, tracker.peers)
	assert.Eventually(t, func() bool {
		return slices.Equal(f.ended(), []uint64{c.GetConnectionId()})
	}, _soon, _tick)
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

	tr := transport(t)
	conn, err := tr.Dial(ctx, lis.Addr(),
		clientTLS(http3.NextProtoH3), nil)
	require.NoError(t, err)

	server, err := lis.Accept(ctx)
	require.NoError(t, err)
	<-server.HandshakeComplete()

	assertTold(t, f, tracker, tr.Conn.LocalAddr(),
		func() { _ = conn.CloseWithError(0, "") })
}

// deafConn drops what it receives, as the owner of a forged address does.
type deafConn struct{ net.PacketConn }

func (c deafConn) ReadFrom(b []byte) (int, net.Addr, error) {
	for {
		if n, from, err := c.PacketConn.ReadFrom(b); err != nil {
			return n, from, err
		}
	}
}

// The ClientHello of a forged address is not told: a flood of them would fill
// the dataplane.
func TestFlowTrackerSkipsForgedQUIC(t *testing.T) {
	f := &fakeDataplane{}
	tracker := trackerOf(t, f)
	hellos := make(chan struct{}, 1)
	conf := tlsOf(t, tracker)
	follow := conf.GetConfigForClient
	conf.GetConfigForClient = func(chi *tls.ClientHelloInfo) (*tls.Config,
		error) {
		defer func() { hellos <- struct{}{} }()

		return follow(chi)
	}

	lis, err := network.QuicListen("127.0.0.1:0", network.WithTLSConfig(conf))
	require.NoError(t, err)
	t.Cleanup(func() { _ = lis.Close() })

	pc, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	t.Cleanup(func() { _ = pc.Close() })

	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		<-hellos
		cancel()
	}()

	_, err = (&quic.Transport{Conn: deafConn{pc}}).Dial(ctx, lis.Addr(),
		clientTLS(http3.NextProtoH3), nil)
	require.ErrorIs(t, err, context.Canceled)

	assert.Zero(t, openOf(tracker))
	assert.Empty(t, f.told(0))
}

// dialFor a connection of tr to lis for domain, accepted.
func dialFor(t *testing.T, tr *quic.Transport, lis *network.QuicListener,
	domain string) *quic.Conn {
	t.Helper()

	conf := clientTLS(http3.NextProtoH3)
	conf.ServerName = domain

	conn, err := tr.Dial(t.Context(), lis.Addr(), conf, nil)
	require.NoError(t, err)
	_, err = lis.Accept(t.Context())
	require.NoError(t, err)

	return conn
}

// Two connections of one UDP socket, to two domains: the bytes are of the
// first one, and of the second once the first closed.
func TestFlowTrackerSharedQUICSocket(t *testing.T) {
	const other = "blog.example.com"

	f := &fakeDataplane{}
	tracker := trackerOf(t, f)
	conf := tlsOf(t, tracker)
	conf.GetConfigForClient = func(chi *tls.ClientHelloInfo) (*tls.Config,
		error) {
		tracker.follow(chi.ServerName, network.HelloConn(chi))

		return nil, nil
	}

	lis, err := network.QuicListen("127.0.0.1:0", network.WithTLSConfig(conf))
	require.NoError(t, err)
	t.Cleanup(func() { _ = lis.Close() })

	tr := transport(t)
	first := dialFor(t, tr, lis, _testDomain)
	dialFor(t, tr, lis, other)
	require.Equal(t, 2, openOf(tracker))

	require.Eventually(t, func() bool { return len(f.told(0)) != 0 },
		_soon, _tick)
	require.NoError(t, first.CloseWithError(0, ""))
	require.Eventually(t, func() bool { return len(f.ended()) == 1 },
		_soon, _tick)

	told := f.told(0)
	require.Len(t, told, 2)
	assert.Equal(t, "rsc_"+_testDomain, told[0].GetResourceId())
	assert.Equal(t, "rsc_"+other, told[1].GetResourceId())
	assert.Equal(t, told[0].GetClientPort(), told[1].GetClientPort())
	assert.Equal(t, []uint64{told[0].GetConnectionId()}, f.ended())
}

// quicPair a QUIC connection from a client to an edge telling tracker.
func quicPair(t *testing.T, tracker *flowTracker) *quic.Conn {
	t.Helper()

	lis, err := network.QuicListen("127.0.0.1:0",
		network.WithTLSConfig(tlsOf(t, tracker)))
	require.NoError(t, err)
	t.Cleanup(func() { _ = lis.Close() })

	conn, err := transport(t).Dial(t.Context(), lis.Addr(),
		clientTLS(http3.NextProtoH3), nil)
	require.NoError(t, err)

	server, err := lis.Accept(t.Context())
	require.NoError(t, err)

	// answers whatever comes, as an edge does
	go func() {
		for {
			stream, err := server.AcceptStream(context.Background())
			if err != nil {
				return
			}

			_, _ = io.Copy(stream, stream)
			_ = stream.Close()
		}
	}()

	return conn
}

// transport a network of a client: a UDP socket of its own.
func transport(t *testing.T) *quic.Transport {
	t.Helper()

	pc, err := net.ListenUDP("udp",
		&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)

	tr := &quic.Transport{Conn: pc}
	t.Cleanup(func() {
		_ = tr.Close()
		_ = pc.Close()
	})

	return tr
}

// echo sends a message on conn and waits for the answer.
func echo(t *testing.T, conn *quic.Conn) {
	t.Helper()

	stream, err := conn.OpenStreamSync(t.Context())
	require.NoError(t, err)
	_, err = stream.Write([]byte("hello"))
	require.NoError(t, err)
	require.NoError(t, stream.Close())

	_, err = io.ReadAll(stream)
	require.NoError(t, err)
}

// move has conn go on from another network, whose port it returns.
func move(t *testing.T, conn *quic.Conn) int {
	t.Helper()

	to := transport(t)
	path, err := conn.AddPath(to)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(t.Context(), _soon)
	defer cancel()

	require.NoError(t, path.Probe(ctx))
	require.NoError(t, path.Switch())

	return to.Conn.LocalAddr().(*net.UDPAddr).Port
}

// A client that moves to another network (connection migration) keeps the id
// of its connection, told with the new address.
func TestFlowTrackerFollowsMovedQUIC(t *testing.T) {
	tests := []struct {
		name string
		// notice has the tracker look at the address
		notice func(*flowTracker, *quic.Conn)
	}{
		{"while open", func(tracker *flowTracker, _ *quic.Conn) {
			tracker.followMoves()
		}},
		{"when closed", func(_ *flowTracker, conn *quic.Conn) {
			_ = conn.CloseWithError(0, "")
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeDataplane{}
			tracker := trackerOf(t, f)
			conn := quicPair(t, tracker)
			echo(t, conn)
			tracker.followMoves()

			port := move(t, conn)
			require.Eventually(t, func() bool {
				echo(t, conn)
				return remotePort(tracker) == port
			}, _soon, _tick)
			tt.notice(tracker, conn)

			require.Eventually(t, func() bool {
				return len(f.told(0)) == 2
			}, _soon, _tick)

			assertMoved(t, f.told(0)[0], f.told(0)[1], port)
		})
	}
}

// assertMoved checks that second is the connection of first, from port.
func assertMoved(t *testing.T, first, second *dataplanepb.Connection,
	port int) {
	t.Helper()

	assert.NotZero(t, first.GetConnectionId())
	assert.Equal(t, first.GetConnectionId(), second.GetConnectionId())
	assert.Equal(t, first.GetResourceId(), second.GetResourceId())
	assert.NotEqual(t, first.GetClientPort(), second.GetClientPort())
	assert.EqualValues(t, port, second.GetClientPort())
}

// remotePort the current port of the client of the one open connection.
func remotePort(tracker *flowTracker) int {
	tracker.mu.Lock()
	defer tracker.mu.Unlock()

	for c := range tracker.open {
		return c.conn.RemoteAddr().(*net.UDPAddr).Port
	}

	return 0
}

func TestFlowTrackerTellsPassthrough(t *testing.T) {
	f := &fakeDataplane{}
	tracker := trackerOf(t, f)

	upstream, err := tls.Listen("tcp", "127.0.0.1:0",
		&tls.Config{Certificates: []tls.Certificate{issued(t, _testDomain)}})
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
		network.WithPassthrough(func(string) (network.Passthrough, bool) {
			return network.Passthrough{
				Addrs: []string{upstream.Addr().String()},
			}, true
		}),
		network.WithOnPassthrough(
			func(ns string, conn *network.StdConn) {
				tracker.follow(ns, conn)
			}))
	require.NoError(t, err)
	t.Cleanup(func() { _ = lis.Close() })

	conn, err := tls.Dial("tcp", lis.Addr().String(), clientTLS())
	require.NoError(t, err)

	assertTold(t, f, tracker, conn.LocalAddr(), func() { _ = conn.Close() })
}

// fixedConn is a connection whose client does not move, and never closes.
type fixedConn struct{ addr net.Addr }

func (c fixedConn) RemoteAddr() net.Addr { return c.addr }
func (fixedConn) OnOpen(fn func())       { fn() }
func (fixedConn) OnClose(func())         {}

// connect tells tracker a connection of port, and returns it.
func connect(tracker *flowTracker, port int) *openConn {
	return connectFrom(tracker,
		&net.TCPAddr{IP: net.IPv4(203, 0, 113, 2), Port: port})
}

func connectFrom(tracker *flowTracker, client net.Addr) *openConn {
	c := tracker.connection("shop", fixedConn{client})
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

// A connection that closes while the dataplane restarts is told all the same.
func TestFlowTrackerTellsClosedMeanwhile(t *testing.T) {
	tracker := newTracker(settingOf)

	closed := connect(tracker, 1)
	open := connect(tracker, 2)

	// the call breaks
	tracker.putBack(tracker.take(true))
	tracker.remove(closed)

	taken := tracker.take(true)
	assert.ElementsMatch(t,
		[]*dataplanepb.Connection{closed.told, open.told},
		taken.conns, "each once")
	assert.Equal(t, []uint64{closed.told.GetConnectionId()}, taken.closed)

	// breaks again
	tracker.putBack(taken)
	assert.Equal(t, taken.closed, tracker.take(false).closed)
}

// The packets of two connections of one client end are of the one that is
// told: the older QUIC one, whose socket both share, and the newer TCP one,
// the client having dropped the other.
func TestFlowTrackerTellsOnePerPeer(t *testing.T) {
	ip := net.IPv4(203, 0, 113, 2)
	tests := []struct {
		name string
		give net.Addr
		// wantFirst the one told of the two while both are open
		wantFirst int
	}{
		{"quic", &net.UDPAddr{IP: ip, Port: 1}, 0},
		{"tcp", &net.TCPAddr{IP: ip, Port: 1}, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tracker := newTracker(settingOf)
			conns := []*openConn{connectFrom(tracker, tt.give),
				connectFrom(tracker, tt.give)}
			first, other := conns[tt.wantFirst], conns[1-tt.wantFirst]

			taken := tracker.take(false).conns
			assert.Same(t, first.told, taken[len(taken)-1])
			assert.Equal(t, []*dataplanepb.Connection{first.told},
				tracker.take(true).conns, "told again")

			tracker.remove(first)
			assert.Equal(t, news{
				conns:  []*dataplanepb.Connection{other.told},
				closed: []uint64{first.told.GetConnectionId()},
			}, tracker.take(false), "its turn")

			tracker.remove(other)
			assert.Empty(t, tracker.take(false).conns)
			assert.Empty(t, tracker.peers)
		})
	}
}

// The dataplane reads that a connection closed after that it opened.
func TestNewsRequests(t *testing.T) {
	n := news{conns: make([]*dataplanepb.Connection, _trackBatch+1),
		closed: make([]uint64, _trackBatch+1)}

	var got [][2]int
	for _, req := range n.requests() {
		got = append(got, [2]int{len(req.GetConnections()),
			len(req.GetClosedConnectionIds())})
	}

	assert.Equal(t, [][2]int{{_trackBatch, 0}, {1, 0},
		{0, _trackBatch}, {0, 1}}, got)
}

// Without a dataplane the connections go on, and the backlog is bounded.
func TestFlowTrackerBoundsBacklog(t *testing.T) {
	tracker := newTracker(settingOf)

	for port := range _trackBacklog + 10 {
		connect(tracker, port+1)
	}

	assert.Len(t, tracker.fresh, _trackBacklog)
	assert.Len(t, tracker.take(false).conns, _trackBacklog+10,
		"all the open ones")
	assert.Empty(t, tracker.take(false).conns)

	for c := range tracker.open {
		tracker.remove(c)
	}

	assert.Len(t, tracker.closed, _trackBacklog)
}

func TestFlowTrackerSkipsNoResource(t *testing.T) {
	tracker := &flowTracker{setting: settingOf}

	assert.Nil(t, tracker.connection("local",
		fixedConn{&net.TCPAddr{Port: 1}}))
	assert.Nil(t, tracker.connection("shop", fixedConn{&net.UnixAddr{}}))
}

func TestFlowTrackerOff(t *testing.T) {
	tracker, err := newFlowTracker(&settingpb.Config{}, settingOf)

	require.NoError(t, err)
	require.Nil(t, tracker)
	assert.NoError(t, tracker.close())
}

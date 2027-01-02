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
	"errors"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"net"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/controlplane/pkg/clients"
	"github.com/sentinez/core/szgrpc/client/connection"
	dataplanepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/dataplane/v1"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	transportpb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/transport/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/pkg/network"
	"google.golang.org/grpc"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/protobuf/proto"
)

const (
	// _trackBatch the connections of a message to the dataplane.
	_trackBatch = 512
	// _trackBacklog the connections waiting for the dataplane, past which
	// all the open ones are told again instead.
	_trackBacklog = 16 * _trackBatch
	// _trackRetryFirst and _trackRetryMax bound the wait before the dataplane
	// is called again.
	_trackRetryFirst = time.Second
	_trackRetryMax   = 30 * time.Second
	// _trackMoves how often the clients that moved to another address are
	// looked for. What they carry meanwhile is not lost: the dataplane
	// keeps it aside (pending) until it is told.
	_trackMoves = 5 * time.Second
	// _trackPing notices a dataplane gone without closing the call.
	_trackPing = 30 * time.Second
)

// openConn a connection to the edge.
type openConn struct {
	// told what the dataplane is told of it, if it is the one to tell of
	// its peer: replaced when the client moves, never changed, for it may
	// be being sent
	told *dataplanepb.Connection
	// peer the address in told, conn has the current one
	peer netip.AddrPort
	conn network.ClientConn
}

// peerKey is the end of a client, all the dataplane knows a packet by.
type peerKey struct {
	addr     netip.AddrPort
	protocol transportpb.Protocol
}

func (c *openConn) key() peerKey {
	return peerKey{addr: c.peer, protocol: c.told.GetProtocol()}
}

// flowTracker tells the dataplane the resource of the connections of the
// edge, which counts their bandwidth by it. It holds back no connection: it
// tells them later, from its own goroutine. Only close accepts a nil
// one, the tracker of an edge without a dataplane.
type flowTracker struct {
	client  dataplanepb.DataPlaneServiceClient
	setting func(ns string) (*edgepb.Setting, error)

	mu sync.Mutex
	// open the connections, told all at the start of each call: a dataplane
	// that restarts forgot them
	open map[*openConn]struct{}
	// peers the open connections of each client end: the first one is told,
	// the others only once it is their turn
	peers map[peerKey][]*openConn
	// fresh what is not told yet of them; overflow when it was too much
	fresh    []*dataplanepb.Connection
	overflow bool
	// closed the ids of those that closed, not told yet
	closed []uint64
	// wake has a value when fresh, overflow or closed changed
	wake chan struct{}

	cancel context.CancelFunc
	done   chan struct{}
	conn   *grpc.ClientConn
}

// newFlowTracker the tracker of the dataplane of SZ_DATAPLANE_URI, nil when
// unset. setting loads the setting of a namespace.
func newFlowTracker(conf *settingpb.Config,
	setting func(ns string) (*edgepb.Setting, error),
) (*flowTracker, error) {
	uri := conf.Get(settingpb.Sz_SZ_DATAPLANE_URI)
	if uri == "" {
		return nil, nil
	}

	host, files, err := connection.TLSFromConfig(conf).ForURI(uri)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", settingpb.Sz_SZ_DATAPLANE_URI, err)
	}

	client, conn, err := clients.DialDataPlane(host, files,
		conf.Get(settingpb.Sz_SZ_SERVICE_TOKEN),
		grpc.WithKeepaliveParams(
			keepalive.ClientParameters{Time: _trackPing}))
	if err != nil {
		return nil, fmt.Errorf("dataplane client: %w", err)
	}

	t := startFlowTracker(client, setting)
	t.conn = conn

	return t, nil
}

func startFlowTracker(client dataplanepb.DataPlaneServiceClient,
	setting func(ns string) (*edgepb.Setting, error)) *flowTracker {
	ctx, cancel := context.WithCancel(context.Background())
	t := newTracker(setting)
	t.client, t.cancel = client, cancel

	go t.run(ctx)

	return t
}

// newTracker a tracker that does not run.
func newTracker(setting func(ns string) (*edgepb.Setting, error),
) *flowTracker {
	return &flowTracker{
		setting: setting,
		open:    make(map[*openConn]struct{}),
		peers:   make(map[peerKey][]*openConn),
		wake:    make(chan struct{}, 1),
		done:    make(chan struct{}),
	}
}

// close stops telling the connections.
func (t *flowTracker) close() error {
	if t == nil {
		return nil
	}

	t.cancel()
	<-t.done

	if t.conn == nil {
		return nil
	}

	return t.conn.Close()
}

// follow tells conn, of namespace ns, from when it is open until it closes.
func (t *flowTracker) follow(ns string, conn network.ClientConn) {
	if c := t.connection(ns, conn); c != nil {
		conn.OnOpen(func() {
			t.add(c)
			conn.OnClose(func() { t.remove(c) })
		})
	}
}

// connection of conn as it opens, with the id its bandwidth is counted
// by; nil when it is of no resource.
func (t *flowTracker) connection(ns string,
	conn network.ClientConn) *openConn {
	st, err := t.setting(ns)
	if err != nil {
		return nil
	}

	resourceId := st.GetIngress().GetResource().GetId()
	if resourceId == "" {
		return nil
	}

	addr := conn.RemoteAddr()

	peer, ok := network.PeerAddr(addr)
	if !ok {
		return nil
	}

	protocol := transportpb.Protocol_PROTOCOL_TCP
	if _, udp := addr.(*net.UDPAddr); udp {
		protocol = transportpb.Protocol_PROTOCOL_QUIC
	}

	return &openConn{peer: peer, conn: conn,
		told: &dataplanepb.Connection{
			ConnectionId: newConnectionId(),
			ClientIp:     peer.Addr().AsSlice(),
			ClientPort:   uint32(peer.Port()),
			Protocol:     protocol,
			ResourceId:   resourceId,
			TenantId:     st.GetMetadata().GetTenantId(),
		}}
}

func (t *flowTracker) add(c *openConn) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.open[c] = struct{}{}
	t.join(c)
}

// join adds c to those of its peer, and tells it when it is the first;
// t.mu is held. Two TCP connections are of one peer when the client dropped
// the older, which the edge did not notice yet: the newer is first. Two QUIC
// ones may be open on one UDP socket: the older stays first, for a packet
// does not tell which it is of.
func (t *flowTracker) join(c *openConn) {
	key := c.key()

	at := 0
	if key.protocol == transportpb.Protocol_PROTOCOL_QUIC {
		at = len(t.peers[key])
	}

	t.peers[key] = slices.Insert(t.peers[key], at, c)
	if at == 0 {
		t.push(c.told)
	}
}

// leave removes c from those of its peer, and tells the next one when it was
// the first; t.mu is held.
func (t *flowTracker) leave(c *openConn) {
	key := c.key()
	was := t.tells(c)

	rest := slices.DeleteFunc(t.peers[key],
		func(o *openConn) bool { return o == c })
	if len(rest) == 0 {
		delete(t.peers, key)
		return
	}

	t.peers[key] = rest
	if was {
		t.push(rest[0].told)
	}
}

// tells whether c is the connection told of its peer; t.mu is held.
func (t *flowTracker) tells(c *openConn) bool {
	conns := t.peers[c.key()]

	return len(conns) != 0 && conns[0] == c
}

// push has told sent to the dataplane; t.mu is held.
func (t *flowTracker) push(told *dataplanepb.Connection) {
	if len(t.fresh) < _trackBacklog {
		t.fresh = append(t.fresh, told)
	} else {
		t.overflow = true
	}

	t.signal()
}

// signal wakes sendAll.
func (t *flowTracker) signal() {
	select {
	case t.wake <- struct{}{}:
	default:
	}
}

// followMoves tells the new address of the clients that moved.
func (t *flowTracker) followMoves() {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.moveAll()
}

// moveAll has the connections told by their current address; t.mu is held.
func (t *flowTracker) moveAll() {
	for c := range t.open {
		t.move(c)
	}
}

// move sets told to the current address of the client of c, and tells it when
// it is a new one. The id stays, so the bandwidth goes on with the same
// connection. t.mu is held.
func (t *flowTracker) move(c *openConn) {
	peer, ok := network.PeerAddr(c.conn.RemoteAddr())
	if !ok || peer == c.peer {
		return
	}

	t.leave(c)

	told := proto.CloneOf(c.told)
	told.ClientIp = peer.Addr().AsSlice()
	told.ClientPort = uint32(peer.Port())
	c.peer, c.told = peer, told

	t.join(c)
}

// newConnectionId draws the id of a connection, never 0. It is random
// rather than a count: the edge may restart while the dataplane still knows
// the connections of before.
func newConnectionId() uint64 {
	return rand.Uint64N(math.MaxUint64) + 1
}

// remove forgets c, closed, and tells it. Its client may have moved just
// before. Of too many closed ones the dataplane finds out by itself, later.
func (t *flowTracker) remove(c *openConn) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.move(c)
	t.leave(c)
	delete(t.open, c)

	if len(t.closed) < _trackBacklog {
		t.closed = append(t.closed, c.told.GetConnectionId())
		t.signal()
	}
}

// news what the dataplane is told at once.
type news struct {
	conns []*dataplanepb.Connection
	// closed ids, of connections told in conns or before
	closed []uint64
}

// requests the messages that tell n: all of conns before closed.
func (n news) requests() []*dataplanepb.TrackConnectionsRequest {
	var reqs []*dataplanepb.TrackConnectionsRequest
	for batch := range slices.Chunk(n.conns, _trackBatch) {
		reqs = append(reqs, &dataplanepb.TrackConnectionsRequest{
			Connections: batch})
	}

	for batch := range slices.Chunk(n.closed, _trackBatch) {
		reqs = append(reqs, &dataplanepb.TrackConnectionsRequest{
			ClosedConnectionIds: batch})
	}

	return reqs
}

// take what to tell: the fresh connections, with all the open ones when all
// or when there were too many, and the closed ones.
func (t *flowTracker) take(all bool) news {
	t.mu.Lock()
	defer t.mu.Unlock()

	if all {
		t.moveAll()
	}

	taken := news{conns: t.fresh, closed: t.closed}
	if all || t.overflow {
		taken.conns = t.withOpen(t.fresh)
	}

	t.fresh, t.closed = nil, nil
	t.overflow = false

	return taken
}

// withOpen fresh, where those closed meanwhile are, then the open connections
// to tell, each once: the last one told of a peer has its packets. t.mu is
// held.
func (t *flowTracker) withOpen(
	fresh []*dataplanepb.Connection) []*dataplanepb.Connection {
	open := make(map[*dataplanepb.Connection]struct{}, len(t.peers))
	for _, conns := range t.peers {
		open[conns[0].told] = struct{}{}
	}

	conns := slices.DeleteFunc(fresh,
		func(told *dataplanepb.Connection) bool {
			_, ok := open[told]
			return ok
		})

	return slices.AppendSeq(conns, maps.Keys(open))
}

// putBack has taken told in the next call: this one broke. Too many are left
// out, but for the open ones, all told then.
func (t *flowTracker) putBack(taken news) {
	t.mu.Lock()
	defer t.mu.Unlock()

	// first: a client may have moved again since
	if len(taken.conns)+len(t.fresh) <= _trackBacklog {
		t.fresh = append(taken.conns, t.fresh...)
	}

	if len(taken.closed)+len(t.closed) <= _trackBacklog {
		t.closed = append(taken.closed, t.closed...)
	}
}

// run calls the dataplane, again when the call breaks, until ctx ends.
func (t *flowTracker) run(ctx context.Context) {
	defer close(t.done)

	retry := _trackRetryFirst
	for {
		start := time.Now()

		err := t.tell(ctx)
		if ctx.Err() != nil {
			return
		}

		// the call lasted: it is not failing in a row
		if time.Since(start) > _trackRetryMax {
			retry = _trackRetryFirst
		}

		szlog.Warnf("edge: dataplane: %v, retrying in %v", err, retry)

		select {
		case <-time.After(retry):
		case <-ctx.Done():
			return
		}

		retry = min(2*retry, _trackRetryMax)
	}
}

var (
	// errCallEnded the dataplane ended the call.
	errCallEnded = errors.New("call ended")
)

// tell the open connections, then each that opens, until the call breaks.
func (t *flowTracker) tell(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	stream, err := t.client.TrackConnections(ctx)
	if err != nil {
		return err
	}

	// answered only once the call is over
	ended := make(chan error, 1)
	go func() {
		err := stream.RecvMsg(&dataplanepb.TrackConnectionsResponse{})
		if err == nil {
			err = errCallEnded
		}

		ended <- err
	}()

	if err := t.sendAll(stream, ended); err != nil {
		return err
	}

	// a send failed with io.EOF only: this one tells why the call ended
	return <-ended
}

// sendAll sends the open connections, then those that open, until the call
// breaks: the error it ended with, or nil when it is still to be read from
// ended.
func (t *flowTracker) sendAll(
	stream dataplanepb.DataPlaneService_TrackConnectionsClient,
	ended <-chan error) error {
	moves := time.NewTicker(_trackMoves)
	defer moves.Stop()

	for all := true; ; all = false {
		taken := t.take(all)
		for _, req := range taken.requests() {
			if err := stream.Send(req); err != nil {
				t.putBack(taken)
				return nil
			}
		}

		select {
		case <-t.wake:
		case <-moves.C:
			t.followMoves()
		case err := <-ended:
			return err
		}
	}
}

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
	"fmt"
	"maps"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/sentinez/controlplane/pkg/clients"
	"github.com/sentinez/core/szgrpc/client/connection"
	"github.com/sentinez/pkg/szlog"
	szuri "github.com/sentinez/pkg/sznet/uri"
	dataplanepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/dataplane/v1"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	transportpb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/transport/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/pkg/network"
	"google.golang.org/grpc"
	"google.golang.org/grpc/keepalive"
)

const (
	// _trackBatch the connections of a message to the dataplane.
	_trackBatch = 512
	// _trackBacklog the connections waiting for the dataplane, past which
	// all the open ones are told again instead.
	_trackBacklog = 16 * _trackBatch
	// _trackRetryMin and _trackRetryMax bound the wait before the dataplane
	// is called again.
	_trackRetryMin = time.Second
	_trackRetryMax = 30 * time.Second
	// _trackPing notices a dataplane gone without closing the call.
	_trackPing = 30 * time.Second
)

// flowTracker tells the dataplane the resource of the connections of the
// edge, which counts their bandwidth by it. It holds back no connection: it
// tells them later, from its own goroutine. A nil one tells nothing.
type flowTracker struct {
	client  dataplanepb.DataPlaneServiceClient
	setting func(ns string) (*edgepb.Setting, error)

	mu sync.Mutex
	// open the connections, told all at the start of each call: a dataplane
	// that restarts forgot them
	open map[*dataplanepb.Connection]struct{}
	// fresh those of open not told yet; overflow when there were too many
	fresh    []*dataplanepb.Connection
	overflow bool
	// wake has a value when fresh or overflow changed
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

	host, files, err := dataplaneAddr(uri, connection.TLSFromConfig(conf))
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
	t := &flowTracker{
		client:  client,
		setting: setting,
		open:    make(map[*dataplanepb.Connection]struct{}),
		wake:    make(chan struct{}, 1),
		cancel:  cancel,
		done:    make(chan struct{}),
	}

	go t.run(ctx)

	return t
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

// terminated tells the connection of the client hello chi, of namespace ns.
func (t *flowTracker) terminated(ns string, chi *tls.ClientHelloInfo) {
	if t == nil || chi.Conn == nil {
		return
	}

	t.follow(ns, chi.Conn.RemoteAddr(), func(closed func()) {
		network.OnHelloClose(chi, closed)
	})
}

// passed tells conn, of namespace ns, forwarded untouched.
func (t *flowTracker) passed(ns string, conn *network.StdConn) {
	if t == nil {
		return
	}

	t.follow(ns, conn.RemoteAddr(), conn.OnClose)
}

// follow tells the connection of remote, of namespace ns, until onClose calls
// what it is given.
func (t *flowTracker) follow(ns string, remote net.Addr,
	onClose func(closed func())) {
	if c := t.connection(ns, remote); c != nil {
		t.add(c)
		onClose(func() { t.remove(c) })
	}
}

// connection what the dataplane is told of a connection of remote, nil when
// it is of no resource.
func (t *flowTracker) connection(ns string,
	remote net.Addr) *dataplanepb.Connection {
	st, err := t.setting(ns)
	if err != nil {
		return nil
	}

	resourceId := st.GetIngress().GetResource().GetId()
	if resourceId == "" {
		return nil
	}

	peer, ok := peerAddr(remote)
	if !ok {
		return nil
	}

	protocol := transportpb.Protocol_PROTOCOL_TCP
	if _, udp := remote.(*net.UDPAddr); udp {
		protocol = transportpb.Protocol_PROTOCOL_QUIC
	}

	return &dataplanepb.Connection{
		ClientIp:   peer.Addr().AsSlice(),
		ClientPort: uint32(peer.Port()),
		Protocol:   protocol,
		ResourceId: resourceId,
		TenantId:   st.GetMetadata().GetTenantId(),
	}
}

func (t *flowTracker) add(c *dataplanepb.Connection) {
	t.mu.Lock()
	t.open[c] = struct{}{}

	if len(t.fresh) < _trackBacklog {
		t.fresh = append(t.fresh, c)
	} else {
		t.overflow = true
	}
	t.mu.Unlock()

	select {
	case t.wake <- struct{}{}:
	default:
	}
}

func (t *flowTracker) remove(c *dataplanepb.Connection) {
	t.mu.Lock()
	delete(t.open, c)
	t.mu.Unlock()
}

// take the connections to tell: the fresh ones, or all the open ones.
func (t *flowTracker) take(all bool) []*dataplanepb.Connection {
	t.mu.Lock()
	defer t.mu.Unlock()

	taken := t.fresh
	if all || t.overflow {
		taken = slices.Collect(maps.Keys(t.open))
	}

	t.fresh = nil
	t.overflow = false

	return taken
}

// run calls the dataplane, again when the call breaks, until ctx ends.
func (t *flowTracker) run(ctx context.Context) {
	defer close(t.done)

	retry := _trackRetryMin
	for {
		start := time.Now()

		err := t.tell(ctx)
		if ctx.Err() != nil {
			return
		}

		// the call lasted: it is not failing in a row
		if time.Since(start) > _trackRetryMax {
			retry = _trackRetryMin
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
	errNoTLS     = errors.New("https needs SZ_TLS_CA, _CERT and _KEY")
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
	for all := true; ; all = false {
		for batch := range slices.Chunk(t.take(all), _trackBatch) {
			err := stream.Send(&dataplanepb.TrackConnectionsRequest{
				Connections: batch,
			})
			if err != nil {
				return nil
			}
		}

		select {
		case <-t.wake:
		case err := <-ended:
			return err
		}
	}
}

// dataplaneAddr the address of the dataplane at uri, http(s)://host:port, and
// the TLS to reach it with: files for https, none for http.
func dataplaneAddr(uri string,
	files connection.TLS) (string, connection.TLS, error) {
	u, err := szuri.Parse(uri)
	if err != nil {
		return "", connection.TLS{}, err
	}

	secure, err := u.Secure("http", "https")
	if err != nil {
		return "", connection.TLS{}, err
	}

	host, err := u.Host()
	if err != nil {
		return "", connection.TLS{}, err
	}

	if !secure {
		return host, connection.TLS{}, nil
	}

	if !files.Enabled() {
		return "", connection.TLS{}, errNoTLS
	}

	return host, files, nil
}

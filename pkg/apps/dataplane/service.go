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
	"context"
	"errors"
	"io"
	"math"
	"net/netip"
	"time"

	"github.com/sentinez/common/szerror"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/controlplane/pkg/headers"
	"github.com/sentinez/core/szhttp"
	dataplanepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/dataplane/v1"
	transportpb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/transport/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmztransport"
	"google.golang.org/grpc"
)

var (
	_ dataplanepb.DataPlaneServiceServer = (*service)(nil)

	errInvalidConnection = errors.New("invalid connection")
)

// _operator is the name of the service token that changes the firewall. The
// edges, which face the internet, have a token too, named after their
// certificate: it only reports their connections.
const _operator = "operator"

// operatorOnly is a server interceptor that refuses every caller but the
// operator, once authorized. Only Status, for the users, is open to others,
// and the stream of TrackConnections, for the edges, does not go through it.
func operatorOnly(ctx context.Context, req any, info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler) (any, error) {
	if info.FullMethod == dataplanepb.DataPlaneService_Status_FullMethodName {
		return handler(ctx, req)
	}

	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return nil, err
	}

	if auth.GetName() != _operator {
		return nil, szerror.StatusForbiddenF(
			"the call needs the service token %q", _operator)
	}

	return handler(ctx, req)
}

// service serves the DataPlaneService over a meter.
type service struct {
	meter    *meter
	firewall *firewall
}

// Status implements dataplanepb.DataPlaneServiceServer.
func (*service) Status(context.Context, *dataplanepb.StatusRequest,
) (*dataplanepb.StatusResponse, error) {
	return &dataplanepb.StatusResponse{Msg: "OK"}, nil
}

// BlockIP implements dataplanepb.DataPlaneServiceServer.
func (s *service) BlockIP(ctx context.Context,
	req *dataplanepb.BlockIPRequest) (*dataplanepb.BlockIPResponse, error) {
	network, err := szhttp.ParsePrefix(req.GetCidr())
	if err != nil {
		return nil, szerror.StatusInvalidArgumentF("cidr: %v", err)
	}

	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return nil, err
	}

	err = s.firewall.block(network,
		time.Duration(req.GetDurationSeconds())*time.Second,
		req.GetReason(), auth.GetName())
	if errors.Is(err, errWideBlock) {
		return nil, szerror.StatusInvalidArgumentF("cidr: %v", err)
	}

	if err != nil {
		return nil, szerror.StatusInternalErrorF("%v", err)
	}

	return &dataplanepb.BlockIPResponse{}, nil
}

// UnblockIP implements dataplanepb.DataPlaneServiceServer.
func (s *service) UnblockIP(_ context.Context,
	req *dataplanepb.UnblockIPRequest,
) (*dataplanepb.UnblockIPResponse, error) {
	network, err := szhttp.ParsePrefix(req.GetCidr())
	if err != nil {
		return nil, szerror.StatusInvalidArgumentF("cidr: %v", err)
	}

	err = s.firewall.unblock(network)
	if errors.Is(err, errNotBlocked) {
		return nil, szerror.StatusNotFoundF("%s: %v", network, err)
	}

	if err != nil {
		return nil, szerror.StatusInternalErrorF("%v", err)
	}

	return &dataplanepb.UnblockIPResponse{}, nil
}

// ListBlockedIPs implements dataplanepb.DataPlaneServiceServer.
func (s *service) ListBlockedIPs(context.Context,
	*dataplanepb.ListBlockedIPsRequest,
) (*dataplanepb.ListBlockedIPsResponse, error) {
	blocks, err := s.firewall.list()
	if err != nil {
		return nil, szerror.StatusInternalErrorF("%v", err)
	}

	resp := &dataplanepb.ListBlockedIPsResponse{
		Blocks: make([]*dataplanepb.BlockedIP, 0, len(blocks)),
	}
	for _, b := range blocks {
		resp.Blocks = append(resp.Blocks, &dataplanepb.BlockedIP{
			Cidr:    b.network.String(),
			Cause:   b.cause,
			Reason:  b.reason,
			By:      b.by,
			Since:   b.since.UnixMilli(),
			Until:   millis(b.until),
			Packets: int64(b.dropped.Packets),
			Bytes:   int64(b.dropped.Bytes),
		})
	}

	return resp, nil
}

// TrackConnections implements dataplanepb.DataPlaneServiceServer.
func (s *service) TrackConnections(stream grpc.ClientStreamingServer[
	dataplanepb.TrackConnectionsRequest,
	dataplanepb.TrackConnectionsResponse]) error {
	for {
		req, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return stream.SendAndClose(
				&dataplanepb.TrackConnectionsResponse{})
		}

		if err != nil {
			return err
		}

		s.read(req)
	}
}

// read tracks the connections of req, then ends the closed ones: one may open
// and close in one message, or leave its address to another.
func (s *service) read(req *dataplanepb.TrackConnectionsRequest) {
	s.track(req.GetConnections())

	for _, id := range req.GetClosedConnectionIds() {
		s.meter.end(id)
	}
}

// track the connections; those that fail are logged once per call: their
// traffic is of no known resource, until the meter has room for them. An
// invalid one never is.
func (s *service) track(connections []*dataplanepb.Connection) {
	var (
		failed int
		last   error
	)

	for _, c := range connections {
		flow, err := flowOf(c)
		if err == nil {
			err = s.meter.track(c.GetConnectionId(), flow, owner{
				resourceId: c.GetResourceId(),
				tenantId:   c.GetTenantId(),
			})
		}

		if err != nil {
			failed++
			last = err
		}
	}

	if failed != 0 {
		szlog.Errorf("dataplane: %d connections not tracked: %v",
			failed, last)
	}
}

// _protocols the protocol of the flow of a connection.
var _protocols = map[transportpb.Protocol]uint8{
	transportpb.Protocol_PROTOCOL_TCP:  dmztransport.TCP,
	transportpb.Protocol_PROTOCOL_QUIC: dmztransport.UDP,
}

func flowOf(c *dataplanepb.Connection) (dmztransport.Flow, error) {
	addr, ok := netip.AddrFromSlice(c.GetClientIp())
	proto, known := _protocols[c.GetProtocol()]
	port := c.GetClientPort()

	if !ok || !known || port == 0 || port > math.MaxUint16 ||
		c.GetResourceId() == "" || c.GetConnectionId() == 0 {
		return dmztransport.Flow{}, errInvalidConnection
	}

	return dmztransport.Flow{
		Client: netip.AddrPortFrom(addr.Unmap(), uint16(port)),
		Proto:  proto,
	}, nil
}

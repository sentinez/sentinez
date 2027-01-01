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
	"net"
	"strconv"

	"github.com/sentinez/common/sznet"
	"github.com/sentinez/controlplane/pkg/identity"
	"github.com/sentinez/core/szgrpc/client/connection"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/sentinez/sentinez/pkg/interceptor"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// _localCaller names the clients of a service without TLS, on loopback.
const _localCaller = "local"

var (
	errNeedsTLS = errors.New("off loopback it requires SZ_TLS_CA, " +
		"SZ_TLS_CERT and SZ_TLS_KEY")
	errNotReachable = errors.New("want the host:port the other services " +
		"reach the edge at")
	errNoConsul = errors.New("it requires SZ_CONSUL_URI")
)

// grpcAddress the listen address of the gRPC service: SZ_EDGE_GRPC_ADDRESS,
// else loopback. Without TLS whoever reaches the service manages the edge:
// only a loopback IP is served then.
func grpcAddress(conf *settingpb.Config) (string, error) {
	key := settingpb.Sz_SZ_EDGE_GRPC_ADDRESS
	addr := conf.GetDefault(key, defaults.EdgeAddress)

	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return "", fmt.Errorf("%s: %w", key, err)
	}

	if !sznet.IsLoopback(host) && !connection.TLSFromConfig(conf).Enabled() {
		return "", fmt.Errorf("%s: %s: %w", key, addr, errNeedsTLS)
	}

	return addr, nil
}

// advertiseAddress the address the edge registers in Consul,
// SZ_EDGE_ADVERTISE_ADDRESS; "" when unset: it is not registered.
func advertiseAddress(conf *settingpb.Config) (string, error) {
	key := settingpb.Sz_SZ_EDGE_ADVERTISE_ADDRESS
	addr := conf.Get(key)
	if addr == "" {
		return "", nil
	}

	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", fmt.Errorf("%s: %w", key, err)
	}

	ip := net.ParseIP(host)
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 || host == "" ||
		ip != nil && ip.IsUnspecified() {
		return "", fmt.Errorf("%s: %q: %w", key, addr, errNotReachable)
	}

	if conf.Get(settingpb.Sz_SZ_CONSUL_URI) == "" {
		return "", fmt.Errorf("%s: %w", key, errNoConsul)
	}

	return addr, nil
}

// serverOptions the internal mTLS of conf, which then authorizes each call
// by its certificate (authorizeCtl); none without it.
func serverOptions(conf *settingpb.Config) ([]grpc.ServerOption, error) {
	tls := connection.TLSFromConfig(conf)
	if !tls.Enabled() {
		return nil, nil
	}

	opts, err := tls.ServerOptions()
	if err != nil {
		return nil, fmt.Errorf("edge: grpc tls: %w", err)
	}

	return append(opts, grpc.ChainUnaryInterceptor(authorizeCtl)), nil
}

// authorizeCtl lets the certificate of szctl make any call, the one of
// szshell those that change nothing, and any other Status alone.
func authorizeCtl(ctx context.Context, req any, info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler) (any, error) {
	if info.FullMethod == edgepb.SentinezEdgeService_Status_FullMethodName {
		return handler(ctx, req)
	}

	switch cn, _ := interceptor.PeerCommonName(ctx); {
	case cn == identity.Ctl:
		return handler(ctx, req)
	case cn == identity.Shell && readOnly(req):
		resp, err := handler(ctx, req)

		return hideHeaders(resp), err
	case cn == identity.Shell:
		return nil, status.Error(codes.PermissionDenied,
			"the shell only reads the edge: change the setting in the "+
				"console")
	default:
		return nil, status.Errorf(codes.PermissionDenied,
			"the certificate of %q may not manage the edge", cn)
	}
}

// callerOf names the client of a call, in the logs and the settings.
func callerOf(ctx context.Context) string {
	if cn, ok := interceptor.PeerCommonName(ctx); ok {
		return cn
	}

	return _localCaller
}

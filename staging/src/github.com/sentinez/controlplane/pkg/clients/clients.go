// Copyright 2025 Duc-Hung Ho.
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
	"github.com/sentinez/controlplane/pkg/identity"
	"github.com/sentinez/controlplane/pkg/rowsize"
	"github.com/sentinez/core/szgrpc/client/connection"
	"github.com/sentinez/core/szgrpc/client/discovery"
	"github.com/sentinez/core/szgrpc/grpcgateway"
	centraldatapb "github.com/sentinez/sentinez/api/proto/sentinez/apps/centraldata/v1"
	commspb "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
	greeterpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/greeter/v1"
	iampb "github.com/sentinez/sentinez/api/proto/sentinez/apps/iam/v1"
	shellpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/shell/v1"
	dataplanepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/dataplane/v1"
	"google.golang.org/grpc"
)

func NewIAM(opts ...discovery.Option,
) (iampb.IdentityAccessManagementServiceClient, error) {

	addr, err := discover(iampb.GetMetaIamServiceKey(), opts)
	if err != nil {
		return nil, err
	}

	conn, err := connection.Conn(addr)
	if err != nil {
		return nil, err
	}

	return iampb.NewIdentityAccessManagementServiceClient(conn), nil
}

// NewCentralData returns the client of centraldata found in consul, and the
// connection to close. tls and token are those of the internal mTLS and of
// the service token; without TLS the call is plaintext.
func NewCentralData(tls connection.TLS, token string,
	opts ...discovery.Option,
) (centraldatapb.CentralDataServiceClient, *grpc.ClientConn, error) {

	addr, err := discover(centraldatapb.GetMetaCentraldataServiceKey(), opts)
	if err != nil {
		return nil, nil, err
	}

	return DialCentralData(addr, tls, token)
}

// DialCentralData is NewCentralData for a known address. The server
// certificate is verified against identity.CentralData. A message may have
// rowsize.MaxMessage bytes.
func DialCentralData(addr string, tls connection.TLS, token string,
) (centraldatapb.CentralDataServiceClient, *grpc.ClientConn, error) {

	conn, err := dialService(addr, identity.CentralData, tls,
		connection.WithBearer(token, tls.Enabled()),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(rowsize.MaxMessage)))
	if err != nil {
		return nil, nil, err
	}

	return centraldatapb.NewCentralDataServiceClient(conn), conn, nil
}

// DialDataPlane returns the client of the dataplane at addr, and the
// connection to close; tls and token are those of NewCentralData. The
// server certificate is verified against identity.Dataplane.
func DialDataPlane(addr string, tls connection.TLS, token string,
	opts ...grpc.DialOption,
) (dataplanepb.DataPlaneServiceClient, *grpc.ClientConn, error) {

	conn, err := dialService(addr, identity.Dataplane, tls, append(opts,
		connection.WithBearer(token, tls.Enabled()))...)
	if err != nil {
		return nil, nil, err
	}

	return dataplanepb.NewDataPlaneServiceClient(conn), conn, nil
}

// DialShell returns the client of szshell at uri, http(s)://host:port, for
// the life of the process; https presents the certificate of tls. The
// server certificate is verified against identity.Shell.
func DialShell(uri string,
	tls connection.TLS) (shellpb.ShellServiceClient, error) {

	addr, tls, err := tls.ForURI(uri)
	if err != nil {
		return nil, err
	}

	conn, err := dialService(addr, identity.Shell, tls)
	if err != nil {
		return nil, err
	}

	return shellpb.NewShellServiceClient(conn), nil
}

// dialService connects to the service serverName at addr.
func dialService(addr, serverName string, tls connection.TLS,
	extra ...grpc.DialOption) (*grpc.ClientConn, error) {

	opts, err := tls.DialOptions(serverName)
	if err != nil {
		return nil, err
	}

	return connection.ConnWith(addr, append(opts, extra...)...)
}

// NewLocalIAM returns a client of hdl over a grpcgateway.LocalConn.
// NewLocalGreeter returns a client of hdl over a grpcgateway.LocalConn.
func NewLocalGreeter(hdl greeterpb.GreeterServiceServer,
) greeterpb.GreeterServiceClient {
	conn := grpcgateway.NewLocalConn()
	greeterpb.RegisterGreeterServiceServer(conn, hdl)

	return greeterpb.NewGreeterServiceClient(conn)
}

// NewComms returns the client of the comms service found
// in consul.
func NewComms(opts ...discovery.Option,
) (commspb.CommsServiceClient, error) {
	addr, err := discover(
		commspb.GetMetaCommsServiceKey(), opts)
	if err != nil {
		return nil, err
	}

	conn, err := connection.Conn(addr)
	if err != nil {
		return nil, err
	}

	return commspb.NewCommsServiceClient(conn), nil
}

// NewLocalComms returns a client of hdl over a
// grpcgateway.LocalConn, and the conn to close: it ends the open streams.
// opts are those of the conn, e.g. the interceptors that authorize the
// calls as on the network.
func NewLocalComms(hdl commspb.CommsServiceServer,
	opts ...grpcgateway.LocalOption,
) (commspb.CommsServiceClient, *grpcgateway.LocalConn) {
	conn := grpcgateway.NewLocalConn(opts...)
	commspb.RegisterCommsServiceServer(conn, hdl)

	return commspb.NewCommsServiceClient(conn), conn
}

// discover returns the address of an instance of serviceKey in the consul
// of opts.
func discover(serviceKey string, opts []discovery.Option) (string, error) {
	dcvr, err := discovery.GetDiscovery(opts...)
	if err != nil {
		return "", err
	}

	srv, err := dcvr.Discover(serviceKey)
	if err != nil {
		return "", err
	}

	return srv.Address, nil
}

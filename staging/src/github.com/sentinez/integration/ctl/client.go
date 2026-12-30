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

package ctl

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/sentinez/common/sznet"
	"github.com/sentinez/core/szgrpc/client/connection"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// _defaultPort the port of an endpoint without one.
const _defaultPort = "8443"

var errPlaintext = errors.New("off loopback without TLS: give --tls-ca, " +
	"--tls-cert and --tls-key, or --insecure to send the settings in clear")

type endpoint struct {
	addr string
	conn *grpc.ClientConn
	edge edgepb.SentinezEdgeServiceClient
}

// client talks to the edges of the endpoints. A call goes to the current
// one; a read that finds it down moves on to the next, and the write that
// follows goes to the one that answered.
type client struct {
	endpoints []endpoint
	current   int
	timeout   time.Duration
}

// newClient the client of the endpoints of p, whose certificates are
// verified by serverName. It dials at the first call.
func newClient(p profile, serverName string, insecure bool,
	timeout time.Duration) (*client, error) {
	tls := connection.TLS{
		CAFile: p.CAFile, CertFile: p.CertFile, KeyFile: p.KeyFile,
	}

	opts, err := tls.DialOptions(serverName)
	if err != nil {
		return nil, err
	}

	c := &client{timeout: timeout}
	for _, addr := range p.Endpoints {
		addr = withPort(addr)
		if !tls.Enabled() && !insecure && !isLoopback(addr) {
			c.close()

			return nil, fmt.Errorf("%s: %w", addr, errPlaintext)
		}

		conn, err := connection.ConnWith(addr, opts...)
		if err != nil {
			c.close()

			return nil, fmt.Errorf("%s: %w", addr, err)
		}

		c.endpoints = append(c.endpoints, endpoint{
			addr: addr, conn: conn,
			edge: edgepb.NewSentinezEdgeServiceClient(conn),
		})
	}

	return c, nil
}

func (c *client) close() {
	for _, e := range c.endpoints {
		_ = e.conn.Close()
	}
}

func withPort(addr string) string {
	if _, _, err := net.SplitHostPort(addr); err != nil {
		return net.JoinHostPort(addr, _defaultPort)
	}

	return addr
}

func isLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}

	return host == "localhost" || sznet.IsLoopback(host)
}

// call calls method on e within the timeout.
func call[Req, Resp any](ctx context.Context, c *client, e endpoint,
	method func(edgepb.SentinezEdgeServiceClient, context.Context, *Req,
		...grpc.CallOption) (*Resp, error), req *Req) (*Resp, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := method(e.edge, ctx, req)
	if err != nil {
		return nil, &callError{endpoint: e.addr, err: err}
	}

	return resp, nil
}

// read calls method, which changes nothing, on the first endpoint that
// answers, from the current one.
func read[Req, Resp any](ctx context.Context, c *client,
	method func(edgepb.SentinezEdgeServiceClient, context.Context, *Req,
		...grpc.CallOption) (*Resp, error), req *Req) (*Resp, error) {
	var errs []error
	for range c.endpoints {
		resp, err := call(ctx, c, c.endpoints[c.current], method, req)
		if err == nil || ctx.Err() != nil || !isDown(err) {
			return resp, err
		}

		errs = append(errs, err)
		c.current = (c.current + 1) % len(c.endpoints)
	}

	return nil, errors.Join(errs...)
}

// write calls method on the current endpoint alone: one that did not
// answer may have done it.
func write[Req, Resp any](ctx context.Context, c *client,
	method func(edgepb.SentinezEdgeServiceClient, context.Context, *Req,
		...grpc.CallOption) (*Resp, error), req *Req) (*Resp, error) {
	return call(ctx, c, c.endpoints[c.current], method, req)
}

// isDown reports whether err is the one of an edge out of reach, or not
// ready.
func isDown(err error) bool {
	code := status.Code(err)

	return code == codes.Unavailable || code == codes.DeadlineExceeded
}

// callError the failure of a call to an endpoint.
type callError struct {
	endpoint string
	err      error
}

func (e *callError) Error() string {
	st := status.Convert(e.err)

	return fmt.Sprintf("%s: %s: %s", e.endpoint, st.Code(), st.Message())
}

func (e *callError) Unwrap() error { return e.err }

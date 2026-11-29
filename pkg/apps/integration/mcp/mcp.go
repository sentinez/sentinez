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

// Package mcp provides the MCP service of Sentinez: the tools of
// integration/mcp over streamable HTTP, for cmd/szmcp.
package mcp

import (
	"context"
	"net/http"

	"github.com/sentinez/core"
	"github.com/sentinez/core/szhttp"
	integrationmcp "github.com/sentinez/integration/mcp"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	stdhttpx "github.com/sentinez/sentinez/pkg/network/httpx/std"
)

// Path the path the streamable HTTP transport is served at.
const Path = "/mcp"

// Server serves the tools of Sentinez over the streamable HTTP transport
// at Path, on the net/http server of stdhttpx.
type Server struct {
	srv szhttp.Server
	mcp http.Handler
}

// NewServer returns the Server of conf, its tools at the version of the
// build.
func NewServer(conf *settingpb.Config) *Server {
	s := &Server{
		srv: stdhttpx.NewServer(conf),
		mcp: integrationmcp.New(core.Version).Handler(),
	}
	s.srv.Handle(s.serve)

	return s
}

// Start listens on address and serves until Shutdown, then returns
// http.ErrServerClosed; opts, e.g. szhttp.WithCertificate, are those of
// the listener.
func (s *Server) Start(address string, opts ...szhttp.ServerOption) error {
	return s.srv.ListenAndServe(address, opts...)
}

// Shutdown stops listening, then waits for the requests in flight until
// ctx is done.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.srv.Shutdown(ctx)
}

// serve hands a request at Path to the MCP handler, which writes on the
// net/http request and response that stdhttpx wraps.
func (s *Server) serve(c szhttp.Context) error {
	hc, ok := c.Unwrap().(*httpx.Context)
	if !ok {
		return szhttp.InternalServerError(c)
	}

	if hc.Request().URL.Path != Path {
		return szhttp.NotFound(c)
	}

	s.mcp.ServeHTTP(hc.Response(), hc.Request())

	return nil
}

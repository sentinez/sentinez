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

// Package szmcp serves business logic over the Model Context Protocol, on
// mark3labs/mcp-go. A tool implements Handler, with typed arguments and
// result, and never imports mcp-go: NewTool adapts it, New serves the
// tools.
package szmcp

import (
	"net/http"

	"github.com/mark3labs/mcp-go/server"
)

// Server serves tools to the MCP clients.
type Server struct {
	mcp *server.MCPServer
}

// New returns the Server name at version, serving tools.
func New(name, version string, tools ...Tool) *Server {
	s := server.NewMCPServer(name, version,
		server.WithToolCapabilities(false),
		server.WithRecovery(),
	)

	for _, t := range tools {
		s.AddTool(t.tool, t.handler)
	}

	return &Server{mcp: s}
}

// Handler serves s over the streamable HTTP transport.
func (s *Server) Handler() http.Handler {
	return server.NewStreamableHTTPServer(s.mcp)
}

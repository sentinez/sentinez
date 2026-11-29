// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package mcp is the MCP server of Sentinez: the tools of package tools,
// on szmcp. The root pkg/apps/integration/mcp serves it.
package mcp

import (
	"github.com/sentinez/core/szmcp"
	"github.com/sentinez/integration/mcp/tools"
)

// Name the MCP server name sent to the clients.
const Name = "sentinez"

// New returns the MCP server of Sentinez at version, serving its tools.
func New(version string) *szmcp.Server {
	return szmcp.New(Name, version, szmcp.NewTool(tools.Hello{}))
}

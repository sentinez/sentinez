// Copyright 2026 Sentinéz Labs.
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

package defaults

// Listen addresses used when the matching setting is unset.
const (
	HTTPSAddress     = "0.0.0.0:443"
	DiscoveryAddress = "0.0.0.0"
	DiscoveryPort    = 3322
	// OlricLocalAddress the Olric bind of an edge alone, out of reach; an
	// edge in a cluster binds a private IP of the host
	OlricLocalAddress = "127.0.0.1"
	OlricPort         = 3320
	// EdgeAddress the gRPC service of the edge, on loopback: off it, it
	// requires the internal mTLS (SZ_EDGE_GRPC_ADDRESS)
	EdgeAddress      = "127.0.0.1:8443"
	APIServerAddress = "0.0.0.0:9000"
	RealtimeAddress  = "0.0.0.0:7778"
	DataplaneAddress = "0.0.0.0:9001"
	// DataplaneInterface the interface the dataplane attaches to.
	DataplaneInterface = "veth0"
	// DataplaneEdgePort the port of HTTPSAddress.
	DataplaneEdgePort = "443"
	// DataplaneFloodBlock the seconds a flooding IP is blocked for.
	DataplaneFloodBlock = "60"
	GreeterAddress      = "0.0.0.0:9001"
	CollectorAddress    = "0.0.0.0:9002"
	CentralDataAddress  = "0.0.0.0:9003"
	// MCPAddress the MCP server, on loopback: it has no auth yet
	MCPAddress = "127.0.0.1:9004"
	// ShellAddress the WebSocket of szshell, for the browsers
	ShellAddress = "0.0.0.0:9005"
	// ShellGRPCAddress the gRPC service of szshell, on loopback: off it, it
	// requires the internal mTLS (SZ_SHELL_GRPC_ADDRESS)
	ShellGRPCAddress = "127.0.0.1:9006"
)

// ProxyConfigKey is the Consul key of the proxy.yaml that the apiserver
// imports and that the edge serves when Consul is configured.
const ProxyConfigKey = "sentinez/proxy.yaml"

// Ids the request context starts with, kept by the requests that match no
// setting. TenantId is also the one of a setting that declares no
// metadata.tenantId: for local use, such a setting is not synced. A
// resource without an id gets one from its namespace instead
// (normalize.ResourceId).
const (
	TenantId   = "tnt_default"
	ResourceId = "rsrc_default"
)

// IsOwnTenant reports whether id is a tenant of its own: neither none nor
// TenantId, the one of a setting for local use.
func IsOwnTenant(id string) bool { return id != "" && id != TenantId }

const (
	SSEPath = "/comms/notifications/stream"
)

// UpstreamMaxConns the bound on the connections of the edge to one
// upstream when SZ_UPSTREAM_MAX_CONNS is unset.
const UpstreamMaxConns = 256

// What the settings of a tenant take of one edge at most, when
// SZ_TENANT_MAX_ROOM_PLACES and SZ_TENANT_MAX_LIMITERS are unset.
const (
	// TenantMaxRoomPlaces about 85 MB once every place is taken
	TenantMaxRoomPlaces = 1_000_000
	TenantMaxLimiters   = 500
)

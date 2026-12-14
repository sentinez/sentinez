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

package edge

import (
	"github.com/sentinez/core/szgrpc"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/sentinez/sentinez/internal/sentinezhttp"
)

//
// Package edge implements the core Edge Server component.
//
// The SentinezEdgeService provides remote procedure call (RPC)
// capabilities over gRPC, allowing other services to connect to edge layer,
// execute remote functions and interact with its internal processing
// pipelines.
//
// Together with the SentinezEdgeServer (HTTP entrypoint), these components
// form the foundation of the edge platform - responsible for traffic
// handling, routing, proxying, policy enforcement.
//
// This package integrates tightly with the `runner` package to ensure
// controlled startup, graceful shutdown, and consistent lifecycle management
// across the entire edge system.
//

func NewSentinezEdgeService(conf *settingpb.Config) *SentinezEdgeService {
	return &SentinezEdgeService{
		Server:              szgrpc.New(),
		SentinezEdgeService: sentinezhttp.NewService(),
		conf:                conf,
	}
}

type SentinezEdgeService struct {
	*szgrpc.Server
	*sentinezhttp.SentinezEdgeService
	conf *settingpb.Config
}

func (e *SentinezEdgeService) Start() error {
	edgepb.RegisterSentinezEdgeServiceServer(e.AsServer(), e)

	return e.Serve(e.conf,
		szgrpc.WithDiscorvery(false),
		szgrpc.WithAddress(defaults.EdgeAddress),
	)
}

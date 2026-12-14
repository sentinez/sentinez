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

package server

import (
	"context"

	"github.com/sentinez/core/szrunner"
	"github.com/sentinez/sentinez/pkg/apps/dmz/edge"
	"github.com/sentinez/sentinez/pkg/cluster/leader"
)

// SentinezEdge serves the traffic and campaigns for the leadership of the zone:
// the leader keeps the zone Status in Consul and follows centraldata for
// the cluster (edge.SentinezEdgeServer.Lead). The elector lives in this app, as
// the tasks of the leader need the stores of the edge.
func SentinezEdge(c *szrunner.Context[edge.SentinezEdgeServer]) {
	c.Inject(edge.NewSentinezEdgeServer, leader.New)

	c.Serve(func(_ context.Context, server *edge.SentinezEdgeServer) error {
		return server.Start()
	})

	c.Serve(func(ctx context.Context, server *edge.SentinezEdgeServer) error {
		return server.Lead(ctx)
	})

	c.OnStop(func(ctx context.Context, server *edge.SentinezEdgeServer) error {
		return server.Shutdown(ctx)
	})
}

func GRPC(c *szrunner.Context[edge.SentinezEdgeService]) {
	c.Inject(edge.NewSentinezEdgeService)

	c.Serve(func(_ context.Context, server *edge.SentinezEdgeService) error {
		return server.Start()
	})

	c.OnStop(func(ctx context.Context, server *edge.SentinezEdgeService) error {
		return server.Shutdown(ctx)
	})
}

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

// Package comms implements the Comms service server.
package comms

import (
	"context"

	commsfac "github.com/sentinez/controlplane/apps/comms/v1/factory"
	commshdl "github.com/sentinez/controlplane/apps/comms/v1/handler"
	"github.com/sentinez/core/szgrpc"
	commspb "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"google.golang.org/grpc"
)

// Comms implements CommsServiceServer.
type Comms struct {
	*szgrpc.Server
	handler *commshdl.Comms
	conf    *settingpb.Config
}

// NewService builds the comms server; opts are the options of the
// gRPC server, at least the authorization of interceptor.ServerOptions:
// without it every method is open.
func NewService(ctx context.Context, conf *settingpb.Config,
	opts []grpc.ServerOption) (*Comms, error) {
	handler, err := commsfac.NewDefaultHandler(ctx, conf)
	if err != nil {
		return nil, err
	}

	return &Comms{
		Server:  szgrpc.New(opts...),
		handler: handler,
		conf:    conf,
	}, nil
}

// Start serves the comms service, registered in consul; opts are
// applied after the defaults, e.g. szgrpc.WithAddress.
func (c *Comms) Start(opts ...szgrpc.ServerOption) error {
	commspb.RegisterCommsServiceServer(
		c.AsServer(), c.handler,
	)

	opts = append(
		[]szgrpc.ServerOption{szgrpc.WithDiscorvery(true)}, opts...,
	)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = c.handler.Run(ctx) // nil once ctx is done
	}()
	defer func() {
		cancel()
		<-done
	}()

	return c.Serve(c.conf, opts...)
}

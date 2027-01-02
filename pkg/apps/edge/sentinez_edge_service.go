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
	"github.com/sentinez/sentinez/internal/dmz/dmzgrpc"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space"
	"github.com/sentinez/sentinez/pkg/interceptor"
)

// NewSentinezEdgeService returns the gRPC service of the edge of conf, on the
// store its HTTP server serves from. It fails on an address off loopback
// without TLS.
func NewSentinezEdgeService(conf *settingpb.Config,
) (*SentinezEdgeService, error) {
	addr, err := grpcAddress(conf)
	if err != nil {
		return nil, err
	}

	advertise, err := advertiseAddress(conf)
	if err != nil {
		return nil, err
	}

	opts, err := interceptor.CertificateOptions(conf, authorizeCtl)
	if err != nil {
		return nil, err
	}

	spaces, err := space.NewRegistry(conf)
	if err != nil {
		return nil, err
	}

	return &SentinezEdgeService{
		Server:              szgrpc.New(opts...),
		SentinezEdgeService: dmzgrpc.NewService(spaces, conf, callerOf),
		conf:                conf,
		addr:                addr,
		advertise:           advertise,
	}, nil
}

type SentinezEdgeService struct {
	*szgrpc.Server
	*dmzgrpc.SentinezEdgeService
	conf *settingpb.Config
	addr string
	// advertise the address registered in Consul, "" to not register
	advertise string
}

func (e *SentinezEdgeService) Start() error {
	edgepb.RegisterSentinezEdgeServiceServer(e.AsServer(), e)

	return e.Serve(e.conf,
		szgrpc.WithAdvertise(e.advertise),
		szgrpc.WithAddress(e.addr),
	)
}

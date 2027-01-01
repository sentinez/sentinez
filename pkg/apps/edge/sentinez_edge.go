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
	"context"
	"errors"
	"sync"

	"github.com/sentinez/common/szlog"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy"
	edgeyaml "github.com/sentinez/sentinez/pkg/apps/edge/yaml"
	"github.com/sentinez/sentinez/pkg/cluster/leader"
)

// NewSentinezEdgeServer returns the edge of conf, not started; elector
// campaigns for the leadership of the zone (Lead).
func NewSentinezEdgeServer(conf *settingpb.Config, elector *leader.Elector,
) (*SentinezEdgeServer, error) {
	setting, err := edgeyaml.LoadSetting(conf)
	if err != nil {
		return nil, err
	}

	proxy, err := dmzproxy.NewProxy(conf, setting)
	if err != nil {
		return nil, err
	}

	flows, err := newFlowTracker(conf, proxy.Memory().Setting().Load)
	if err != nil {
		return nil, err
	}

	if flows != nil {
		proxy.OnConn(flows.follow)
	}

	return &SentinezEdgeServer{
		proxy:   proxy,
		conf:    conf,
		elector: elector,
		flows:   flows,
	}, nil
}

// SentinezEdgeServer is the edge: the proxy serving its traffic, the
// campaign for the leadership of the zone (Lead) and what the dataplane is
// told of the connections.
type SentinezEdgeServer struct {
	// proxy serves the HTTP traffic and owns the store of the settings
	proxy   *dmzproxy.Proxy
	conf    *settingpb.Config
	elector *leader.Elector
	// flows tells the dataplane whose the connections are, nil without one
	flows *flowTracker

	// leading counts the running Lead; leadClosed stops new ones
	leadMu     sync.Mutex
	leadClosed bool
	leading    sync.WaitGroup
}

// Shutdown gracefully stops the Edge Server: it ends the leadership, then
// the proxy, which lets the requests in flight finish.
//
// This method is automatically invoked by the `runner` package
// during the service shutdown phase.
func (s *SentinezEdgeServer) Shutdown(ctx context.Context) error {
	szlog.Debugf("application is shutting down")
	s.endLead()

	// one statement each, in this order: the connections are told until
	// the proxy stopped
	err := s.proxy.Shutdown(ctx)

	return errors.Join(err, s.flows.close())
}

// Start serves the HTTP traffic of the edge until the proxy stops. It is
// called by the runner lifecycle.
func (s *SentinezEdgeServer) Start() error {
	return s.proxy.Start()
}

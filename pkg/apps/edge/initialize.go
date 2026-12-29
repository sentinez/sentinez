// Copyright 2025 Duc-Hung Ho.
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

package edge

import (
	"context"
	"fmt"
	"time"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	szstdhttp "github.com/sentinez/sentinez/internal/szstd/http"
	"github.com/sentinez/sentinez/pkg/option"
)

// _syncTimeout bounds the wait for the cluster and the first load of the
// settings it holds.
const _syncTimeout = 30 * time.Second

func (s *SentinezEdgeServer) initialize() error {
	ctx, cancel := context.WithTimeout(context.Background(), _syncTimeout)
	defer cancel()

	// load the settings of the cluster, share this edge's
	if err := s.memstore.Sync(ctx, s.engine.Reverse, s.setting); err != nil {
		return fmt.Errorf("sync settings: %w", err)
	}

	close(s.synced)

	chain, err := szstdhttp.NewHandler(s.memstore,
		option.WithNamed(edgepb.GetMetaEdgeServiceKey()),
		option.WithExporter(s.logExporter),
		option.WithSecretKey(s.conf.Get(settingpb.Sz_SZ_SECRET_KEY)),
	)
	if err != nil {
		return fmt.Errorf("build chain: %w", err)
	}

	s.chain = chain
	s.engine.Server.Handle(chain.Handle)

	return nil
}

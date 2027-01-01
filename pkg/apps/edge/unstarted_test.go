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

package edge

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newUnstarted a server as the runner builds it, not started.
func newUnstarted(t *testing.T, engine string) *SentinezEdgeServer {
	t.Helper()
	path := filepath.Join(t.TempDir(), "proxy.yaml")
	require.NoError(t, os.WriteFile(path, []byte("setting: {}\n"), 0o600))

	// a free port for the Olric node of the store
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	olric := ln.Addr().String()
	require.NoError(t, ln.Close())

	s, err := NewSentinezEdgeServer(&settingpb.Config{
		Flag: &settingpb.Flag{Engine: engine, ProxyConfig: path},
		Env: map[string]string{
			settingpb.Sz_SZ_OLRIC_ADDRESS.String(): olric,
		},
	}, nil)
	require.NoError(t, err)
	// Olric races with itself when it is stopped while it starts
	<-s.proxy.Memory().Cluster().Ready()

	return s
}

// TestShutdown_NeverStarted the runner stops an edge it built but did not
// serve when a later app fails to build: the error of that app must not be
// hidden by a panic.
func TestShutdown_NeverStarted(t *testing.T) {
	for _, engine := range []string{"quic", "std", "hertz"} {
		t.Run(engine, func(t *testing.T) {
			s := newUnstarted(t, engine)
			ctx, cancel := context.WithTimeout(t.Context(),
				5*time.Second)
			defer cancel()

			assert.NotPanics(t, func() {
				assert.NoError(t, s.Shutdown(ctx))
			})
		})
	}
}

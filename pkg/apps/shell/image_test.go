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

//go:build docker

package shell

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/pkg/apps/shell/relay"
	"github.com/sentinez/sentinez/pkg/apps/shell/sandbox"
	"github.com/sentinez/sentinez/pkg/apps/shell/sandbox/sandboxtest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
)

// fakeEdge answers Status alone.
type fakeEdge struct {
	edgepb.SentinezEdgeServiceClient
}

func (fakeEdge) Status(context.Context, *edgepb.StatusRequest,
	...grpc.CallOption) (*edgepb.StatusResponse, error) {
	return &edgepb.StatusResponse{
		Node: "edge-1", Zone: "SGN", Ready: true,
	}, nil
}

// echoEdge starts an HTTPS server that prints the host and the path of the
// requests, and returns the edge of it.
func echoEdge(t *testing.T) relay.Target {
	t.Helper()

	web := httptest.NewTLSServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprintf(w, "%s %s\n", r.Host, r.RequestURI)
		}))
	t.Cleanup(web.Close)

	return relay.Target{Edge: fakeEdge{}, HTTP: web.Listener.Addr().String()}
}

func prepareImage(ctx context.Context, t *testing.T) sandbox.Sandbox {
	t.Helper()

	docker := sandbox.NewDocker(sandbox.Options{
		Image:   "sentinez/shell",
		Runtime: sandboxtest.Runtime(),
	})
	require.NoError(t, docker.Check(ctx),
		"make sz.shell.sandbox.image.build")

	box, err := docker.Prepare(ctx,
		fmt.Sprintf("image%d", time.Now().UnixNano()))
	require.NoError(t, err)
	t.Cleanup(func() {
		assert.NoError(t, box.Close(context.Background()))
	})

	return box
}

func startImage(t *testing.T) *sandboxtest.Shell {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel)
	box := prepareImage(ctx, t)

	r, err := relay.Listen(ctx, box.Relay(), box.Subnet(), echoEdge(t))
	require.NoError(t, err)
	t.Cleanup(r.Close)

	term, err := box.Start(ctx, []string{
		"SZ_EDGE_NODE=edge-1", "SZ_EDGE_ZONE=SGN",
		"SZ_SHELL_LIFE=1h", "SZ_SHELL_IDLE=15m",
	})
	require.NoError(t, err)

	return sandboxtest.NewShell(ctx, t, term)
}

func TestImage(t *testing.T) {
	s := startImage(t)

	banner := s.Banner(t)
	for _, want := range []string{
		"edge-1", "zone SGN", "after 1h, or", "15m without typing",
	} {
		assert.Contains(t, banner, want)
	}

	tests := []struct {
		name, give, want string
	}{
		{"szctl", "szctl status", "edge-1"},
		{"path as typed", "edge-curl shop.example '/a/../b?c[1]' -k",
			"shop.example /a/../b?c[1]"},
		{"no path", "edge-curl shop.example -k", "shop.example /"},
		{"certificate verified", "edge-curl shop.example", "certificate"},
		{"usage", "edge-curl", "Usage:"},
		{"editor", "echo x >f; vim -es -c s/x/edited/ -c wq f; cat f",
			"edited"},
		{"jq", `echo '{"a":"ok-1"}' | jq -r .a`, "ok-1"},
		{"openssl", "openssl version", "OpenSSL"},
		{"user", "whoami", "shell"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Contains(t, s.Run(t, tt.give+" 2>&1"), tt.want)
		})
	}
}

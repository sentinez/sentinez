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

package handlers

import (
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space"
	"github.com/sentinez/sentinez/pkg/network/httpx/httpxtest"
	"github.com/sentinez/sentinez/pkg/option"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

const (
	_reloadHost    = "reload.example"
	_versionHeader = "X-Version"
)

// versions counts the requests whose traffic rules and route are of two
// settings: the rule names the version in a header, the route in its target.
type versions struct {
	mixed atomic.Int64
}

func (v *versions) AcceptReverse(target string, _ szhttp.ReverseOptions,
) (szhttp.ReverseProxy, error) {
	return &versionOrigin{versions: v, target: target}, nil
}

type versionOrigin struct {
	*versions
	target string
}

func (o *versionOrigin) Serve(ctx szhttp.Context) {
	if o.target != "http://v"+string(ctx.Header([]byte(_versionHeader))) {
		o.mixed.Add(1)
	}

	ctx.SetStatusCode(http.StatusOK)
}

func (*versionOrigin) CloseIdleConnections() {}

// versionSetting the setting of _reloadHost of version n.
func versionSetting(t *testing.T, n int) *edgepb.Setting {
	t.Helper()

	version := strconv.Itoa(n)
	params, err := structpb.NewStruct(map[string]any{
		_versionHeader: version,
	})
	require.NoError(t, err)

	st := benchSetting(_reloadHost, nil)
	st.Ingress.Resource.Locations[0].ProxyPass[0].Server = "v" + version
	st.Delivery = &edgepb.Delivery{TrafficRules: []*deliverypb.TrafficRule{{
		Id:     "trule_version",
		Status: typepb.Status_STATUS_ACTIVE,
		Expr: &secpb.Expression{
			OrCondition: []*secpb.AndCondition{{}}},
		Action: &secpb.TrafficAction{
			Type: secpb.
				TrafficActionType_TRAFFIC_ACTION_TYPE_MODIFY_HEADER,
			Params: params,
		},
	}}}

	return st
}

// traffic the requests of clients, sent until it is stopped.
type traffic struct {
	wg   sync.WaitGroup
	done chan struct{}
	// served the requests answered, failed those of them without a 200
	served, failed atomic.Int64
}

// startTraffic sends requests of _reloadHost through chain from n clients.
func startTraffic(chain *chains.Chain, n int) *traffic {
	tr := &traffic{done: make(chan struct{})}
	for range n {
		tr.wg.Go(func() { tr.client(chain) })
	}

	return tr
}

func (tr *traffic) client(chain *chains.Chain) {
	req := benchRequest(_reloadHost, "192.0.2.1")
	w := httpxtest.NewDiscard()

	for {
		select {
		case <-tr.done:
			return
		default:
		}

		// the headers of the request are the ones of its client
		req.Header.Del(_versionHeader)
		httpxtest.Serve(w, req, func(ctx szhttp.Context) {
			err := chain.Handle(ctx)
			if err != nil || ctx.StatusCode() != http.StatusOK {
				tr.failed.Add(1)
			}
		})
		tr.served.Add(1)
	}
}

func (tr *traffic) stop() {
	close(tr.done)
	tr.wg.Wait()
}

// TestReloadMixesNoTwoSettings a request served while its namespace is
// reloaded runs on one setting: never the rules of one and the routes of
// another.
func TestReloadMixesNoTwoSettings(t *testing.T) {
	const clients, reloads = 4, 200

	origin := &versions{}
	spaces := space.NewLocal(origin.AcceptReverse, versionSetting(t, 0))
	chain, err := New(spaces, option.WithSecretKey(_benchKey),
		option.WithLevel(szlog.LevelFatal))
	require.NoError(t, err)
	t.Cleanup(func() { _ = chain.Close() })

	settings := make([]*edgepb.Setting, 0, reloads)
	for i := range reloads {
		settings = append(settings, versionSetting(t, i+1))
	}

	tr := startTraffic(chain, clients)
	for _, st := range settings {
		spaces.LoadFile(st)
	}
	tr.stop()

	t.Logf("%d requests over %d reloads", tr.served.Load(), reloads)
	assert.Zero(t, origin.mixed.Load())
	assert.Zero(t, tr.failed.Load(), "served all along")
}

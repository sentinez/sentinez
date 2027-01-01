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

package edge

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"testing"

	"github.com/sentinez/controlplane/pkg/identity"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

const (
	_modifyHeader = secpb.TrafficActionType_TRAFFIC_ACTION_TYPE_MODIFY_HEADER
	_redirect     = secpb.TrafficActionType_TRAFFIC_ACTION_TYPE_REDIRECT
)

// callAs calls authorizeCtl with req as the client of the certificate cn,
// in front of a handler that answers resp.
func callAs(t *testing.T, cn string, req, resp any) (any, error) {
	t.Helper()

	cert := &x509.Certificate{Subject: pkix.Name{CommonName: cn}}
	ctx := peer.NewContext(t.Context(), &peer.Peer{
		AuthInfo: credentials.TLSInfo{State: tls.ConnectionState{
			VerifiedChains: [][]*x509.Certificate{{cert}},
		}},
	})

	return authorizeCtl(ctx, req, &grpc.UnaryServerInfo{},
		func(context.Context, any) (any, error) { return resp, nil })
}

func TestAuthorizeCtl_Requests(t *testing.T) {
	tests := []struct {
		name      string
		give      any
		wantShell codes.Code
	}{
		{"list", &edgepb.ListSettingsRequest{}, codes.OK},
		{"get", &edgepb.GetSettingRequest{}, codes.OK},
		{"dry run", &edgepb.PutSettingRequest{DryRun: true}, codes.OK},
		{"put", &edgepb.PutSettingRequest{}, codes.PermissionDenied},
		{"delete", &edgepb.DeleteSettingRequest{}, codes.PermissionDenied},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := callAs(t, identity.Shell, tt.give, nil)
			assert.Equal(t, tt.wantShell, status.Code(err))

			_, err = callAs(t, identity.Ctl, tt.give, nil)
			assert.NoError(t, err)

			_, err = callAs(t, identity.Edge, tt.give, nil)
			assert.Equal(t, codes.PermissionDenied, status.Code(err))
		})
	}
}

// secretSetting a setting with a credential in each header it sets.
func secretSetting(t *testing.T) *edgepb.Setting {
	t.Helper()

	params, err := structpb.NewStruct(map[string]any{"X-Key": "secret"})
	require.NoError(t, err)
	target, err := structpb.NewStruct(map[string]any{"location": "/to"})
	require.NoError(t, err)

	return &edgepb.Setting{
		Ingress: &edgepb.Ingress{Resource: &edgepb.Resource{
			Locations: []*edgepb.Location{{ProxySetHeaders: map[string]string{
				"Authorization": "secret",
			}}},
		}},
		Delivery: &edgepb.Delivery{TrafficRules: []*deliverypb.TrafficRule{
			{Action: &secpb.TrafficAction{
				Type: _modifyHeader, Params: params}},
			{Action: &secpb.TrafficAction{Type: _redirect, Params: target}},
		}},
	}
}

func TestAuthorizeCtl_HidesHeaders(t *testing.T) {
	served := &edgepb.GetSettingResponse{
		Managed: &edgepb.ManagedSetting{Setting: secretSetting(t)},
	}

	got, err := callAs(t, identity.Shell, &edgepb.GetSettingRequest{}, served)
	require.NoError(t, err)
	resp, ok := got.(*edgepb.GetSettingResponse)
	require.True(t, ok)

	s := resp.GetManaged().GetSetting()
	assert.Equal(t, _hidden,
		s.GetIngress().GetResource().GetLocations()[0].
			GetProxySetHeaders()["Authorization"])
	rules := s.GetDelivery().GetTrafficRules()
	assert.Equal(t, map[string]any{"X-Key": _hidden},
		rules[0].GetAction().GetParams().AsMap())
	assert.Equal(t, map[string]any{"location": "/to"},
		rules[1].GetAction().GetParams().AsMap())

	// the setting the edge serves is not the one changed
	assert.Equal(t, "secret", served.GetManaged().GetSetting().
		GetIngress().GetResource().GetLocations()[0].
		GetProxySetHeaders()["Authorization"])

	got, err = callAs(t, identity.Ctl, &edgepb.GetSettingRequest{}, served)
	require.NoError(t, err)
	assert.Same(t, served, got)
}

func TestHideHeaders_NoSetting(t *testing.T) {
	assert.Nil(t, hideHeaders(nil))

	list := &edgepb.ListSettingsResponse{}
	assert.Same(t, list, hideHeaders(list))

	var failed *edgepb.GetSettingResponse
	assert.Equal(t, failed, hideHeaders(failed))
}

func advertiseConf(addr, consul string) *settingpb.Config {
	return &settingpb.Config{Env: map[string]string{
		settingpb.Sz_SZ_EDGE_ADVERTISE_ADDRESS.String(): addr,
		settingpb.Sz_SZ_CONSUL_URI.String():             consul,
	}}
}

func TestAdvertiseAddress(t *testing.T) {
	const consul = "http://consul:8500"

	tests := []struct {
		name       string
		give       string
		giveConsul string
		want       string
		wantErr    bool
	}{
		{"unset", "", consul, "", false},
		{"a name", "edge.01:8443", consul, "edge.01:8443", false},
		{"v6", "[fd00::1]:8443", consul, "[fd00::1]:8443", false},
		{"no consul", "edge.01:8443", "", "", true},
		{"no port", "edge.01", consul, "", true},
		{"bad port", "edge.01:http", consul, "", true},
		{"port 0", "edge.01:0", consul, "", true},
		{"no host", ":8443", consul, "", true},
		{"every interface", "0.0.0.0:8443", consul, "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := advertiseAddress(
				advertiseConf(tt.give, tt.giveConsul))

			require.Equal(t, tt.wantErr, err != nil, "%v", err)
			assert.Equal(t, tt.want, got)
		})
	}
}

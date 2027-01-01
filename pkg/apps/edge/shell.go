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
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
)

// _hidden stands for a value the shell does not show.
const _hidden = "REDACTED"

// readOnly reports whether req changes nothing on the edge: a dry run of
// PutSetting, which szctl diff calls, does not.
func readOnly(req any) bool {
	switch r := req.(type) {
	case *edgepb.ListSettingsRequest, *edgepb.GetSettingRequest:
		return true
	case *edgepb.PutSettingRequest:
		return r.GetDryRun()
	default:
		return false
	}
}

// managedResponse a response that holds a setting.
type managedResponse interface {
	proto.Message
	GetManaged() *edgepb.ManagedSetting
}

// hideHeaders resp with the values of the headers sent to the upstreams
// hidden, which may be their credentials. resp is left as it is: its
// setting is the one the edge serves.
func hideHeaders(resp any) any {
	if m, ok := resp.(managedResponse); !ok || m.GetManaged() == nil {
		return resp
	}

	hidden, ok := proto.Clone(resp.(proto.Message)).(managedResponse)
	if !ok {
		return resp
	}

	setting := hidden.GetManaged().GetSetting()
	for _, loc := range setting.GetIngress().GetResource().GetLocations() {
		for name := range loc.GetProxySetHeaders() {
			loc.ProxySetHeaders[name] = _hidden
		}
	}

	for _, rule := range setting.GetDelivery().GetTrafficRules() {
		hideParams(rule.GetAction())
	}

	return hidden
}

// hideParams hides the headers action sets, its params.
func hideParams(action *secpb.TrafficAction) {
	if action.GetType() !=
		secpb.TrafficActionType_TRAFFIC_ACTION_TYPE_MODIFY_HEADER {
		return
	}

	for name := range action.GetParams().GetFields() {
		action.Params.Fields[name] = structpb.NewStringValue(_hidden)
	}
}

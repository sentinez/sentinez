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

package httpingresseventrepo

import (
	"testing"

	"github.com/sentinez/controlplane/apps/collector/v1/storage/chartquery/chartquerytest"
	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
)

// _unrolled the fields in no rollup: the views counting the client ip serve
// its charts, those of the others scan the events.
var _unrolled = []string{
	httppb.IngressEvent_ClientIp,
	httppb.IngressEvent_Fingerprint,
	httppb.IngressEvent_ResponseContentType,
}

func TestRollupsHoldEveryField(t *testing.T) {
	chartquerytest.AssertRolledUp(t, _spec.Columns.Fields, _spec.Key,
		_spec.Rollups, _unrolled...)
}

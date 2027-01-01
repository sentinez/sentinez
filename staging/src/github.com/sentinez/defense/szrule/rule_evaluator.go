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

package szrule

import (
	"github.com/sentinez/core/szhttp"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
)

func visit(ctx szhttp.Request, cond *secpb.Condition) bool {
	switch cond.GetSource() {
	case secpb.FieldSource_FIELD_SOURCE_PATH:
		return matchSourcePath(ctx, cond)
	case secpb.FieldSource_FIELD_SOURCE_QUERY:
		return matchSourceQuery(ctx, cond)
	case secpb.FieldSource_FIELD_SOURCE_BODY:
		return matchSourceBody(ctx, cond)
	case secpb.FieldSource_FIELD_SOURCE_HEADER:
		return matchSourceHeader(ctx, cond)
	case secpb.FieldSource_FIELD_SOURCE_METHOD:
		return matchSourceMethod(ctx, cond)
	case secpb.FieldSource_FIELD_SOURCE_HOST:
		return matchSourceHost(ctx, cond)
	case secpb.FieldSource_FIELD_SOURCE_IP:
		return matchSourceIP(ctx, cond)
	case secpb.FieldSource_FIELD_SOURCE_TLS:
		return matchSourceTLS(ctx, cond)
	case secpb.FieldSource_FIELD_SOURCE_JA4:
		return matchSourceJA4(ctx, cond)
	case secpb.FieldSource_FIELD_SOURCE_TLS_GROUP:
		return matchSourceTLSGroup(ctx, cond)
	case secpb.FieldSource_FIELD_SOURCE_TLS_PQC:
		return matchSourceTLSPQC(ctx, cond)
	default:
		return _bypass
	}
}

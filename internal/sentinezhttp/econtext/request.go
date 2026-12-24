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

// Package econtext reads the edge data a request carries in the X slot of
// its szhttp.Context: the namespace, the rules it matched, its upstream
// and the headers the edge set on it.
package econtext

import "github.com/sentinez/core/szhttp"

// RuleRequest what a rule event records of its request.
type RuleRequest struct {
	Id, Domain, Scheme, Path, Query, Ip string
	ResourceId, TenantId                string
	MatchedTime                         int64 // milisec
}

// RuleRequestOf the RuleRequest of ctx. Its strings outlive the request,
// as the events are exported after it, and are cut (see KeepValue).
func RuleRequestOf(ctx szhttp.Context) RuleRequest {
	return RuleRequest{
		Id:          ctx.RequestId(),
		Domain:      KeepValue(ctx, ctx.Host()),
		Scheme:      ctx.Scheme(),
		Path:        KeepValue(ctx, ctx.URI()),
		Query:       KeepValue(ctx, ctx.QueryStr()),
		Ip:          szhttp.Keep(ctx, ctx.RequestIP()),
		ResourceId:  ctx.ResourceId(),
		TenantId:    ctx.TenantId(),
		MatchedTime: ctx.RequestTime().UnixMilli(),
	}
}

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

package szhttp

import (
	"cmp"

	"github.com/sentinez/common/szlog"
)

var _ RequestContext = (*BaseContext)(nil)

// DefaultBodyLimitBytes how much of the request body Body reads when
// BodyLimit is 0: the default of the WAF (12.5 MiB).
const DefaultBodyLimitBytes = 13107200

// BaseContext the ids, the scope and the body limit of a request. As the
// context embedding it, it is not safe for concurrent use.
type BaseContext struct {
	// The ids, "" until set, once until Reset.
	requestId  string
	resourceId string
	tenantId   string

	// bodyLimit caps the request body Body reads, 0 = the default of the
	// implementation.
	bodyLimit int64

	varied bool

	// scope what the host resolved the request to, nil until set.
	scope any

	// The ids until set, kept by Reset.
	defaultResourceId string
	defaultTenantId   string
}

// NewBaseContext returns a BaseContext whose TenantId and ResourceId are
// tenantId and resourceId until they are set.
func NewBaseContext(tenantId, resourceId string) *BaseContext {
	return &BaseContext{
		defaultResourceId: resourceId,
		defaultTenantId:   tenantId,
	}
}

// RequestId implements [RequestContext].
func (b *BaseContext) RequestId() string {
	return b.requestId
}

// ResourceId implements [RequestContext].
func (b *BaseContext) ResourceId() string {
	return cmp.Or(b.resourceId, b.defaultResourceId)
}

// SetRequestId implements [RequestContext].
func (b *BaseContext) SetRequestId(id string) {
	setOnce(&b.requestId, id)
}

// SetResourceId implements [RequestContext]; an empty id keeps the
// default one.
func (b *BaseContext) SetResourceId(id string) {
	setOnce(&b.resourceId, id)
}

// SetTenantId implements [RequestContext]; an empty id keeps the default
// one.
func (b *BaseContext) SetTenantId(id string) {
	setOnce(&b.tenantId, id)
}

// setOnce sets dst to id unless it is set already; an empty id sets
// nothing.
func setOnce(dst *string, id string) {
	if id == "" {
		return
	}

	if *dst != "" {
		szlog.Warn("http context: id has already been set")
		return
	}

	*dst = id
}

// TenantId implements [RequestContext].
func (b *BaseContext) TenantId() string {
	return cmp.Or(b.tenantId, b.defaultTenantId)
}

// BodyLimit implements [RequestContext].
func (b *BaseContext) BodyLimit() int64 {
	return b.bodyLimit
}

// SetBodyLimit implements [RequestContext]. A negative n is 0.
func (b *BaseContext) SetBodyLimit(n int64) {
	b.bodyLimit = max(n, 0)
}

// Varied implements [RequestContext].
func (b *BaseContext) Varied() bool {
	return b.varied
}

// SetVaried implements [RequestContext].
func (b *BaseContext) SetVaried(v bool) {
	b.varied = v
}

// Scope implements [RequestContext].
func (b *BaseContext) Scope() any {
	return b.scope
}

// SetScope implements [RequestContext].
func (b *BaseContext) SetScope(v any) {
	b.scope = v
}

func (b *BaseContext) Reset() {
	if b == nil {
		return
	}

	b.bodyLimit = 0
	b.varied = false
	b.scope = nil

	b.requestId = ""
	b.tenantId = ""
	b.resourceId = ""
}

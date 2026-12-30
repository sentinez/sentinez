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

package ingress

import (
	"io"

	"github.com/sentinez/common/szsync"
	"github.com/sentinez/contrib/pkg/bytesconv"
	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
	"github.com/sentinez/sentinez/pkg/mmdb"
)

// _maxHeadersCap the largest headers buffer an event keeps in the
// pool: the rare larger one, of a request with huge headers, is dropped.
const _maxHeadersCap = 16 << 10

var (
	_ io.Closer          = (*IngressEvent)(nil)
	_ mmdb.CountrySetter = (*IngressEvent)(nil)
	_ mmdb.AsnSetter     = (*IngressEvent)(nil)

	_pool = szsync.NewPoolCtr(func() *IngressEvent {
		return &IngressEvent{IngressEvent: &httppb.IngressEvent{}}
	})
)

// IngressEvent a pooled httppb.IngressEvent, released on Close.
type IngressEvent struct {
	*httppb.IngressEvent

	// headers the bytes of Headers, reused by the next uses of the event
	headers []byte
}

// Close releases ie to the pool.
func (ie *IngressEvent) Close() error {
	Release(ie)

	return nil
}

// SetCountry asks mmdb.DB.Fill for the client country.
func (ie *IngressEvent) SetCountry(isoCode string) {
	ie.Country = isoCode
}

// SetAsn asks mmdb.DB.Fill for the client autonomous system.
func (ie *IngressEvent) SetAsn(number int64) {
	ie.Asn = number
}

// HeadersBuf returns the empty buffer of ie, for the lines of its
// headers handed back to SetHeaders: reusing it spares an allocation
// per request.
func (ie *IngressEvent) HeadersBuf() []byte {
	return ie.headers[:0]
}

// SetHeaders sets the Headers of ie to b, the buffer of HeadersBuf the
// lines were appended to, without a copy: Headers is valid until ie is
// released, so the loggers must not keep it past their call (see
// szlog.EventExporter).
func (ie *IngressEvent) SetHeaders(b []byte) {
	ie.headers = b
	ie.Headers = bytesconv.B2s(b)
}

// Acquire returns a reset IngressEvent of the pool.
func Acquire() *IngressEvent {
	return _pool.Get()
}

// Release resets obj and puts it back in the pool.
func Release(obj *IngressEvent) {
	obj.ResetVT()
	if cap(obj.headers) > _maxHeadersCap {
		obj.headers = nil
	}
	_pool.Put(obj)
}

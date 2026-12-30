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

package szrand

import (
	crand "crypto/rand"
	"math/big"
	"math/rand/v2"
	"os"
	"strings"
	"sync"

	"github.com/google/uuid"
	gonanoid "github.com/matoous/go-nanoid/v2"
	"github.com/oklog/ulid/v2"
	"github.com/sentinez/common/szdef/prefix"
	"github.com/sentinez/common/szsync"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

const _charset = "abcdefghijklmnopqrstuvwxyz" +
	"ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

func RandomString(n int) (string, error) {
	result := make([]byte, n)
	charsetLen := int64(len(_charset))
	for i := range n {
		idxBig, err := crand.Int(crand.Reader, big.NewInt(charsetLen))
		if err != nil {
			return "", err
		}
		result[i] = _charset[idxBig.Int64()]
	}
	return string(result), nil
}

// _zone is "<SZ_ZONE>-", the zone the service is deployed in, prefixing
// every generated id ("" when unset). It is read on the first New*Id call,
// once the env file is loaded.
var _zone = sync.OnceValue(loadZone)

// NewUUID returns a prefixed, never zoned UUID: the primary key of a
// record, matched by the proto id prefix rules.
func NewUUID(p prefix.Prefix) string {
	return p.Key() + uuid.NewString()
}

// NewNanoId returns a zoned, prefixed nanoid.
func NewNanoId(p prefix.Prefix) string {
	id, _ := gonanoid.New()
	return zoned(p, id)
}

// _entropy the generators the ULIDs draw their entropy from. crypto/rand
// makes a getrandom syscall per read on a kernel without its vDSO (Linux <
// 6.11), so ULIDs take it from a ChaCha8, cryptographically strong and
// seeded from crypto/rand, one per goroutine at a time: no syscall nor
// lock per id, unlike ulid.Make, whose monotonic reader takes one global
// mutex per id.
var _entropy = szsync.NewPoolCtr(newChaCha8)

// NewULID returns a zoned, prefixed ULID, sortable by creation time to the
// millisecond: the id of requests and the events raised while handling
// them.
func NewULID(p prefix.Prefix) string {
	// Not ulid.New nor String: each allocates, where the id returned is to
	// be the only allocation. The time and the sizes are always valid.
	var id ulid.ULID
	_ = id.SetTime(ulid.Now())

	r := _entropy.Get()
	_, _ = r.Read(id[6:]) // past the time; a ChaCha8 never fails a read
	_entropy.Put(r)

	var text [ulid.EncodedSize]byte
	_ = id.MarshalTextTo(text[:])

	return zoned(p, string(text[:]))
}

func zoned(p prefix.Prefix, id string) string {
	return _zone() + p.Key() + id
}

// newChaCha8 returns a ChaCha8 of a seed of its own, from crypto/rand,
// which never fails (it crashes the program instead).
func newChaCha8() *rand.ChaCha8 {
	var seed [32]byte
	_, _ = crand.Read(seed[:])

	return rand.NewChaCha8(seed)
}

func loadZone() string {
	zone := os.Getenv(settingpb.Sz_SZ_ZONE.String())
	if zone == "" {
		return ""
	}

	return strings.ToLower(zone) + "-"
}

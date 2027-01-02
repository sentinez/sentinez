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

package cluster

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"slices"

	"github.com/olric-data/olric"
)

const (
	// _maxEntry the most bytes of a record the DMap holds under one key.
	// Olric keeps an entry, its key and its header in one table of 1 MiB.
	// Its size is the same for every DMap of a node, and each partition of
	// each DMap has a table: a larger one costs the heap of the edge that
	// many times over.
	_maxEntry = 1<<20 - 4<<10
	// _maxParts bounds what a malformed record makes a node read.
	_maxParts = 1 << 10
	// _partMark ends the name of the key in the one of its parts; no key
	// of a SyncMap holds it.
	_partMark = "\x00"
)

// partKey the key of the part n of the value key had at version.
func partKey(key string, version uint64, n int) string {
	buf := append([]byte(key), _partMark...)
	buf = binary.BigEndian.AppendUint64(buf, version)

	return string(binary.BigEndian.AppendUint16(buf, uint16(n)))
}

// cutPart the key and the version of the value a part belongs to; false when
// name is not the one of a part.
func cutPart(name string) (key string, version uint64, ok bool) {
	head := len(name) - 8 - 2
	if head < 1 || name[head-1:head] != _partMark {
		return "", 0, false
	}

	return name[:head-1], binary.BigEndian.Uint64([]byte(name[head:])), true
}

// putParts stores the payload of rec in parts when rec is larger than an
// entry of dm may be, and returns what to store under key. The parts
// are of this version alone and stored first: who finds the record finds
// them, and never the ones of another value.
func putParts(ctx context.Context, dm olric.DMap, key string,
	rec record) ([]byte, error) {
	buf := rec.encode()
	if len(buf) <= _maxEntry {
		return buf, nil
	}

	parts := slices.Collect(slices.Chunk(rec.payload, _maxEntry))
	if len(parts) > _maxParts {
		return nil, fmt.Errorf("%d bytes do not fit %d parts",
			len(rec.payload), _maxParts)
	}

	for n, part := range parts {
		err := dm.Put(ctx, partKey(key, rec.version, n), part)
		if err != nil {
			return nil, fmt.Errorf("part %d: %w", n, err)
		}
	}

	rec.payload, rec.parts = nil, len(parts)

	return rec.encode(), nil
}

// joinParts returns rec with the payload dm holds in parts, if it does.
func joinParts(ctx context.Context, dm olric.DMap, key string,
	rec record) (record, error) {
	if rec.parts == 0 {
		return rec, nil
	}

	var payload bytes.Buffer
	for n := range rec.parts {
		resp, err := dm.Get(ctx, partKey(key, rec.version, n))
		if err != nil {
			return rec, fmt.Errorf("part %d: %w", n, err)
		}

		part, err := resp.Byte()
		if err != nil {
			return rec, fmt.Errorf("part %d: %w", n, err)
		}

		payload.Write(part)
	}

	rec.payload, rec.parts = payload.Bytes(), 0

	return rec, nil
}

// contents what a scan of the DMap of a map found.
type contents struct {
	// records the records by key, without their payload
	records map[string]record
	// parts the keys of the parts
	parts map[string]struct{}
}

func newContents() *contents {
	return &contents{
		records: make(map[string]record),
		parts:   make(map[string]struct{}),
	}
}

// addPart keeps name when it is the key of a part, and reports whether it
// is.
func (c *contents) addPart(name string) bool {
	_, _, ok := cutPart(name)
	if ok {
		c.parts[name] = struct{}{}
	}

	return ok
}

// whole reports whether the DMap holds all the parts of the record of key:
// a node that goes takes its partitions along.
func (c *contents) whole(key string) bool {
	rec := c.records[key]
	for n := range rec.parts {
		if _, ok := c.parts[partKey(key, rec.version, n)]; !ok {
			return false
		}
	}

	return true
}

// replaced the keys of the parts of the values older than the ones stored.
func (c *contents) replaced() []string {
	var names []string
	for name := range c.parts {
		key, version, _ := cutPart(name)
		if rec, ok := c.records[key]; ok && version < rec.version {
			names = append(names, name)
		}
	}

	return names
}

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

package topvalues

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	collectorrepos "github.com/sentinez/controlplane/apps/collector/v1/repos"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventsql"
	es "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	"github.com/sentinez/controlplane/pkg/eventfilter"
)

var _ collectorrepos.TopValuer = (*Reader)(nil)

// Reader the TopValuer of an event table.
type Reader struct {
	src  es.Source
	cols eventsql.Columns
}

// Open returns the Reader of the events of src, filtered on cols, counting
// their Fields (in their order when the names are empty); cols are in the
// dialect d.
func Open(src es.Source, d es.Dialect, cols eventsql.Columns) *Reader {
	cols.Dialect = d

	return &Reader{src: src, cols: cols}
}

// TopValues implements TopValuer.
func (r *Reader) TopValues(ctx context.Context, filter *eventfilter.Filter,
	names []string, limit uint64) (*collectorrepos.TopValues, error) {
	fields, err := pick(r.cols, names)
	if err != nil {
		return nil, err
	}

	b := sq.Select().From(r.src.Table().Name.String())
	b, err = eventsql.Where(b, filter, r.cols)
	if err != nil {
		return nil, err
	}

	q, err := query(b, r.cols.Dialect, fields, limit)
	if err != nil {
		return nil, err
	}

	rows, err := es.Collect(ctx, r.src, q, collect)
	if err != nil {
		return nil, err
	}

	return group(rows, fields), nil
}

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

// Package eventsql makes the SQL of the filters of package eventfilter, on
// the columns of an event table.
package eventsql

import (
	"fmt"

	sq "github.com/Masterminds/squirrel"
	es "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	"github.com/sentinez/controlplane/pkg/eventfilter"
	"github.com/sentinez/pkg/szstorage/dbx/query"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

// Columns the columns of an event table the filters apply to.
type Columns struct {
	// RequestId the request id of the events: the id of an http event.
	RequestId  string
	ResourceId string
	// TenantId the tenant of the events; a filter by tenant needs it.
	TenantId    string
	MatchedTime string
	// Fields those a match may filter, and their top values count, in
	// this order.
	Fields []Field
	// Dialect the SQL of the engine the events are in: set by the reader
	// of the events.
	Dialect es.Dialect
}

// Apply adds the conditions, order and paging of f, nil included, to b;
// a Match of a field cols does not have is an eventfilter.ErrUnknownField.
func Apply(b sq.SelectBuilder, f *eventfilter.Filter,
	cols Columns) (sq.SelectBuilder, error) {
	b, err := Where(b, f, cols)
	if err != nil {
		return b, err
	}

	b = b.OrderBy(cols.MatchedTime + " DESC")
	if f == nil {
		return b, nil
	}

	return page(b, f.Page), nil
}

// page the rows of b of the page p, all of them when it has no size.
func page(b sq.SelectBuilder, p *typepb.Pages) sq.SelectBuilder {
	size, index := int(p.GetSize()), int(p.GetIndex())
	if size == 0 || index == 0 {
		return b
	}

	return b.Limit(uint64(size)).Offset(uint64(query.GetOffset(index, size)))
}

// Where adds the conditions of f, nil included, to b: its requests,
// resources, matches and time range, not its page; a Match of a field cols
// does not have is an eventfilter.ErrUnknownField, one of a value it cannot
// hold an ErrInvalidValue.
func Where(b sq.SelectBuilder, f *eventfilter.Filter,
	cols Columns) (sq.SelectBuilder, error) {
	conds, err := condsOf(f, cols)
	if err != nil {
		return b, err
	}

	for _, cond := range conds {
		b = b.Where(cond)
	}

	return b, nil
}

// Cond the conditions of f, nil included, as one: none, a nil Sqlizer,
// without any; the errors are those of Where.
func Cond(f *eventfilter.Filter,
	cols Columns) (sq.Sqlizer, error) {
	conds, err := condsOf(f, cols)
	if err != nil || len(conds) == 0 {
		return nil, err
	}

	return sq.And(conds), nil
}

// condsOf the conditions of f, nil included: its matches, tenants,
// requests, resources and time range.
func condsOf(f *eventfilter.Filter,
	cols Columns) ([]sq.Sqlizer, error) {
	if f == nil {
		return nil, nil
	}

	conds := make([]sq.Sqlizer, 0, len(f.Matches)+4)
	for _, m := range f.Matches {
		field, err := cols.Field(m.Field)
		if err != nil {
			return nil, err
		}

		cond, err := condition(m, field, cols.Dialect)
		if err != nil {
			return nil, err
		}
		conds = append(conds, cond)
	}

	if len(f.TenantIds) > 0 {
		if cols.TenantId == "" {
			return nil, fmt.Errorf("%w: tenant", eventfilter.ErrUnknownField)
		}
		conds = append(conds, sq.Eq{cols.TenantId: f.TenantIds})
	}

	return append(conds, scope(f, cols)...), nil
}

// scope the conditions of the requests, resources and time range of f.
func scope(f *eventfilter.Filter, cols Columns) []sq.Sqlizer {
	var conds []sq.Sqlizer
	if len(f.RequestIds) > 0 {
		conds = append(conds, sq.Eq{cols.RequestId: f.RequestIds})
	}
	if len(f.ResourceIds) > 0 {
		conds = append(conds, sq.Eq{cols.ResourceId: f.ResourceIds})
	}
	if !f.From.IsZero() {
		conds = append(conds,
			sq.GtOrEq{cols.MatchedTime: f.From.UnixMilli()})
	}
	if !f.To.IsZero() {
		conds = append(conds, sq.Lt{cols.MatchedTime: f.To.UnixMilli()})
	}

	return conds
}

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

package timescale

import (
	"time"

	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	"github.com/sentinez/controlplane/pkg/query"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/platform/postgres"
	dbxts "github.com/sentinez/pkg/szstorage/dbx/platform/timescale"
)

var _ eventstore.Dialect = Dialect{}

// Dialect the PostgreSQL of TimescaleDB.
type Dialect struct{}

// Bucket implements eventstore.Dialect: time_bucket of the millis.
func (Dialect) Bucket(width time.Duration, column string) string {
	return dbxts.BucketMillis(width, column)
}

// Cast implements eventstore.Dialect.
func (Dialect) Cast(expr string, t dbx.ColumnType) string {
	return expr + "::" + postgres.Dialect{}.SQLType(t)
}

// Has implements eventstore.Dialect.
func (Dialect) Has(array, value string) string {
	return value + " = ANY(" + array + ")"
}

// Unnest implements eventstore.Dialect.
func (Dialect) Unnest(array string) string {
	return "unnest(" + array + ")"
}

// Elements implements eventstore.Dialect: a lateral unnest.
func (d Dialect) Elements(array string) (string, string) {
	return query.Lateral(query.DistinctElements(
			d.Cast(d.Unnest(array), dbx.Text))),
		query.NullIfEmpty("elements.element")
}

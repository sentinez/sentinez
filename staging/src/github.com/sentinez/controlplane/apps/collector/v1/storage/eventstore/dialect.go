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

package eventstore

import (
	"time"

	"github.com/sentinez/common/szstorage/dbx"
)

// Dialect the SQL expressions of an engine, where engines differ; the rest
// of the queries is the SQL they share. An expression passed in is one
// operand: parenthesized when it is not a name or a call.
type Dialect interface {
	// Bucket the start, in millis, of the bucket of width of column, a time
	// in millis.
	Bucket(width time.Duration, column string) string
	// Cast expr to the type t.
	Cast(expr string, t dbx.ColumnType) string
	// Has whether the array holds value: value is one of array.
	Has(array, value string) string
	// InNetwork whether the text expr is an IP of network, a CIDR as text;
	// false when expr is not an IP.
	InNetwork(expr, network string) string
	// Unnest the rows of the elements of the array, one per element, as a
	// select item.
	Unnest(array string) string
	// Elements a table of the distinct elements of the array expr, to join
	// to the rows holding it, and the column of an element, as text.
	Elements(array string) (table, column string)
}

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

// AggFn is an aggregate function whose values merge: that of two sets of
// rows gives the one of both.
type AggFn string

const (
	Count AggFn = "count"
	Sum   AggFn = "sum"
	Min   AggFn = "min"
	Max   AggFn = "max"
)

// Aggregate a column of a view: Fn of Expr over the rows of a bucket, ex:
// {Fn: Count, Expr: "*", As: "total"}.
type Aggregate struct {
	Fn   AggFn
	Expr string
	As   string
}

// SQL the aggregate of the rows of the source.
func (a Aggregate) SQL() string {
	return string(a.Fn) + "(" + a.Expr + ")"
}

// MergedSQL the same of the rows of a view holding a: a count stays a BIGINT.
func (a Aggregate) MergedSQL() string {
	if a.Fn == Count {
		return "sum(" + a.As + ")::BIGINT"
	}

	return string(a.Fn) + "(" + a.As + ")"
}

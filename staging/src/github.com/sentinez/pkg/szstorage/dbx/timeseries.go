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

package dbx

import "time"

// TimeSeries describes a table of events, written once and read by time
// range: what an engine of event storage (a hypertable, a MergeTree) is
// made of. It reaches no database.
type TimeSeries struct {
	Schema Schema
	// TimeColumn partitions the rows, a BIGINT column of Schema holding
	// unix milliseconds.
	TimeColumn string
	// Partition the time range of a partition (a chunk), the engine's
	// default when zero.
	Partition time.Duration
	// Retention drops the rows older than it; they are kept forever when
	// zero.
	Retention time.Duration
}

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

// Package eventfilter holds the filters of the event reads, whatever stores
// the events: eventsql makes the SQL of them.
package eventfilter

import (
	"time"

	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

// Filter selects the events of a list, latest matched first; a zero
// field does not filter.
type Filter struct {
	RequestIds  []string
	ResourceIds []string
	// TenantIds an ErrUnknownField for the events of no tenant.
	TenantIds []string
	// Matches all of them, on fields of the events.
	Matches []Match
	// From and To bound the matched time, From inclusive, To exclusive.
	From time.Time
	To   time.Time
	Page *typepb.Pages
}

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

// Package retention holds how long the events are kept: the storage drops
// the older ones, and the business logic refuses to read them.
package retention

import "time"

const (
	// Events how long the events, and their histograms, are kept: the
	// longest month, 31 days, whose recap is made once it is over, and a
	// few days to make it again when that fails.
	Events = 35 * 24 * time.Hour
	// AuditLogs how long the audit logs, and their histograms, are kept.
	AuditLogs = 90 * 24 * time.Hour
)

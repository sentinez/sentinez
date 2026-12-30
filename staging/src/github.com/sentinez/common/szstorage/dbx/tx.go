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

import "context"

// Transactor runs functions in a transaction of a database, whichever it
// is: the business logic groups the writes of several repositories with it.
type Transactor interface {
	// Do calls fn in a transaction, which the calls given the context of
	// fn join: committed when fn returns nil, else rolled back and the
	// error of fn returned. In a transaction already, fn joins it. The
	// context must not be used once fn returned, nor by several
	// goroutines at once.
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

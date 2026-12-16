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

// Package byname upserts the rules of a proxy.yaml among the stored ones,
// matched by name: the file carries no id the services keep.
package byname

import (
	"context"
	"errors"
	"fmt"
)

// ErrUnnamed is returned for a rule without a name: rules are matched by
// name on import, so it would be duplicated every time.
var ErrUnnamed = errors.New("rule without a name")

// Named is a rule matched by name on import.
type Named interface {
	GetId() string
	GetName() string
}

// Upsert writes each of models with write, given the id of the stored
// model of the same name: empty when none has it, to create it. Stored
// models missing from models are left untouched.
func Upsert[M Named](ctx context.Context, stored, models []M,
	write func(ctx context.Context, m M, id string) error) error {
	ids := make(map[string]string, len(stored))
	for _, m := range stored {
		ids[m.GetName()] = m.GetId()
	}

	for _, m := range models {
		if m.GetName() == "" {
			return ErrUnnamed
		}

		if err := write(ctx, m, ids[m.GetName()]); err != nil {
			return fmt.Errorf("%q: %w", m.GetName(), err)
		}
	}

	return nil
}

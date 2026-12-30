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

package pgrepo

import (
	"context"
	"errors"
	"testing"

	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/platform/postgres"
	sztable "github.com/sentinez/common/szstorage/table"
	centraldatarepos "github.com/sentinez/controlplane/apps/centraldata/v1/repos"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errLost = errors.New("lost")

// notices the changes a notifier delivers before it is lost.
type notices []postgres.Change

func (n *notices) Next(context.Context) (postgres.Change, error) {
	if len(*n) == 0 {
		return postgres.Change{}, errLost
	}
	change := (*n)[0]
	*n = (*n)[1:]

	return change, nil
}

func (*notices) Close(context.Context) error { return nil }

func TestSubscriptionNamesItsTables(t *testing.T) {
	sub := &subscription{
		notifier: &notices{
			{Table: "other", Id: "a"},
			{Table: "Dev_SecRules", Op: "UPDATE", Id: "b"},
		},
		tables: map[string]dbx.Table{
			"dev_secrules": sztable.SecuritySecRules},
	}

	got, err := sub.Next(t.Context())

	require.NoError(t, err)
	assert.Equal(t, centraldatarepos.Change{
		Table: sztable.SecuritySecRules, Op: "UPDATE", Id: "b"}, got)

	_, err = sub.Next(t.Context())
	assert.ErrorIs(t, err, errLost)
}

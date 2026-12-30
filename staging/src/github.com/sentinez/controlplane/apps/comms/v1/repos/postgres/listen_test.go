// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package pgrepo

import (
	"context"
	"testing"

	"github.com/sentinez/common/szstorage/dbx/platform/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// notices the changes a notifier delivers before it is lost.
type notices []postgres.Change

func (n *notices) Next(context.Context) (postgres.Change, error) {
	if len(*n) == 0 {
		return postgres.Change{}, assert.AnError
	}
	change := (*n)[0]
	*n = (*n)[1:]

	return change, nil
}

func (*notices) Close(context.Context) error { return nil }

func TestSubscriptionReturnsNewRowsOfItsTable(t *testing.T) {
	sub := &subscription{
		notifier: &notices{
			{Table: "prod_comms_notifications", Op: "INSERT", Id: "a"},
			{Table: "dev_comms_notifications", Op: "UPDATE", Id: "b"},
			{Table: "dev_comms_notifications", Op: "DELETE", Id: "c"},
			{Table: "dev_comms_notifications", Op: "INSERT", Id: "d"},
		},
		relation: "Dev_comms_notifications",
	}

	got, err := sub.Next(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "d", got)

	_, err = sub.Next(t.Context())
	assert.ErrorIs(t, err, assert.AnError)
}

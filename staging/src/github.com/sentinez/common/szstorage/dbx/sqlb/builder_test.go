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

package sqlb_test

import (
	"errors"
	"testing"

	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/platform/postgres"
	"github.com/sentinez/common/szstorage/dbx/sqlb"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

// fakeTable only names its table.
type fakeTable struct {
	dbx.Database[struct{}]
}

func (fakeTable) Dialect() dbx.Dialect { return postgres.Dialect{} }

func (fakeTable) Table() dbx.Table { return "items" }

func (fakeTable) UpdatedAt() string { return dbx.DefaultUpdatedAt }

func (fakeTable) CreatedAt() string { return "owner_created_at" }

func TestSelectBuilderOrdersPagesByCreatedAt(t *testing.T) {
	q := sqlb.SelectBuilder[struct{}](fakeTable{}, &typepb.Pages{
		Index: 2,
		Size:  10,
	}, "id")

	stmt, _, err := q.ToSql()

	require.NoError(t, err)
	assert.Equal(t, "SELECT id FROM items "+
		"ORDER BY owner_created_at DESC LIMIT 10 OFFSET 10", stmt)
}

func TestUpsertBuilder(t *testing.T) {
	q := sqlb.UpsertBuilder[struct{}](fakeTable{}, sqlb.M{
		"name": "a",
		"id":   "itm_1",
		"plan": 2,
	})

	stmt, args, err := q.ToSql()

	require.NoError(t, err)
	assert.Equal(t, "INSERT INTO items (id,name,plan) VALUES (?,?,?) "+
		"ON CONFLICT (id) DO UPDATE SET "+
		"updated_at = now() AT TIME ZONE 'UTC', "+
		"name = EXCLUDED.name, plan = EXCLUDED.plan RETURNING id", stmt)
	assert.Equal(t, []any{"itm_1", "a", 2}, args)
}

func TestInsertBuilder(t *testing.T) {
	q := sqlb.InsertBuilder[struct{}](
		fakeTable{},
		sqlb.M{"name": "a", "id": "itm_1"},
	)

	stmt, args, err := q.ToSql()

	require.NoError(t, err)
	assert.Equal(t,
		"INSERT INTO items (id,name) VALUES (?,?) RETURNING id", stmt)
	assert.Equal(t, []any{"itm_1", "a"}, args)
}

func TestInsertReturning(t *testing.T) {
	q := sqlb.InsertReturning[struct{}](
		fakeTable{},
		sqlb.M{"name": "a", "id": "itm_1"},
		"owner_created_at",
		"id",
		"name",
	)

	stmt, _, err := q.ToSql()

	require.NoError(t, err)
	assert.Equal(t, "INSERT INTO items (id,name) VALUES (?,?) "+
		"RETURNING owner_created_at, id, name", stmt)
}

func TestInsertRowsBuilder(t *testing.T) {
	rows := []string{"a", "b"}

	q, err := sqlb.InsertRowsBuilder[struct{}](fakeTable{},
		[]string{"id", "name"}, rows,
		func(row string) ([]any, error) { return []any{row, row + "!"}, nil })
	require.NoError(t, err)

	stmt, args, err := q.ToSql()

	require.NoError(t, err)
	assert.Equal(t, "INSERT INTO items (id,name) "+
		"VALUES (?,?),(?,?)", stmt)
	assert.Equal(t, []any{"a", "a!", "b", "b!"}, args)
}

func TestInsertRowsBuilderError(t *testing.T) {
	wantErr := errors.New("values")

	_, err := sqlb.InsertRowsBuilder[struct{}](fakeTable{}, []string{"id"},
		[]string{"a"}, func(string) ([]any, error) { return nil, wantErr })

	require.ErrorIs(t, err, wantErr)
}

func TestMOnly(t *testing.T) {
	cols := sqlb.M{"name": "a", "status": 1, "plan": 2}

	got := cols.Only([]string{"status", "name", "missing"})

	assert.Equal(t, sqlb.M{"name": "a", "status": 1}, got)
}

func TestUpdateBuilderOnlyMaskedColumns(t *testing.T) {
	cols := sqlb.M{"name": "a", "status": 1}

	sql, args, err := sqlb.UpdateBuilder[struct{}](fakeTable{}, "id_1").
		SetMap(cols.Only([]string{"name"})).ToSql()

	require.NoError(t, err)
	assert.Equal(t,
		"UPDATE items SET updated_at = ?, name = ? WHERE id = ?", sql)
	assert.Equal(t, []any{"a", "id_1"}, args[1:])
}

func TestProtoJSON(t *testing.T) {
	params, err := structpb.NewStruct(map[string]any{"k": "v"})
	require.NoError(t, err)

	got, err := sqlb.ProtoJSON(params)
	require.NoError(t, err)
	assert.JSONEq(t, `{"k":"v"}`, string(got))

	got, err = sqlb.ProtoJSON((*structpb.Struct)(nil))
	require.NoError(t, err)
	assert.Nil(t, got, "NULL")
}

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

package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/sentinez/pkg/szerror"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errFn = errors.New("fn")

// fakeTx a transaction of no row that records how it ended.
type fakeTx struct {
	pgx.Tx
	execs               int
	committed, rolled   bool
	commitErr, beginErr error
}

func (f *fakeTx) Exec(context.Context, string,
	...any) (pgconn.CommandTag, error) {
	f.execs++

	return pgconn.CommandTag{}, nil
}

func (f *fakeTx) QueryRow(context.Context, string, ...any) pgx.Row {
	return failedRow{err: pgx.ErrNoRows}
}

func (f *fakeTx) Commit(context.Context) error {
	f.committed = f.commitErr == nil

	return f.commitErr
}

func (f *fakeTx) Rollback(context.Context) error {
	f.rolled = !f.committed

	return nil
}

// failedRow a pgx.Row whose Scan fails with err.
type failedRow struct{ err error }

func (r failedRow) Scan(...any) error { return r.err }

// newFake a Tx that begins f, and the number of times it did.
func newFake(f *fakeTx) (*Tx, *int) {
	var begun int

	return &Tx{begin: func(context.Context) (pgx.Tx, error) {
		begun++

		return f, f.beginErr
	}}, &begun
}

func TestTxDo(t *testing.T) {
	tests := []struct {
		name       string
		give       fakeTx
		giveErr    error
		wantErr    error
		wantCommit bool
		wantRolled bool
	}{
		{name: "commits", wantCommit: true},
		{name: "rolls back", giveErr: errFn, wantErr: errFn,
			wantRolled: true},
		{name: "commit fails", give: fakeTx{commitErr: errFn},
			wantErr: errFn, wantRolled: true},
		{name: "begin fails", give: fakeTx{beginErr: errFn},
			wantErr: errFn},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx, _ := newFake(&tt.give)

			err := tx.Do(t.Context(),
				func(context.Context) error { return tt.giveErr })

			assert.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantCommit, tt.give.committed)
			assert.Equal(t, tt.wantRolled, tt.give.rolled)
		})
	}
}

func TestTxDoRollsBackOnPanic(t *testing.T) {
	fake := &fakeTx{}
	tx, _ := newFake(fake)

	assert.Panics(t, func() {
		_ = tx.Do(t.Context(), func(context.Context) error { panic("fn") })
	})

	assert.True(t, fake.rolled)
}

func TestTxDoNestedJoins(t *testing.T) {
	tx, begun := newFake(&fakeTx{})

	err := tx.Do(t.Context(), func(ctx context.Context) error {
		return tx.Do(ctx, func(context.Context) error { return nil })
	})

	require.NoError(t, err)
	assert.Equal(t, 1, *begun)
}

func TestDatabaseJoinsTheTxOfItsContext(t *testing.T) {
	inTx, pool := &fakeTx{}, &fakeTx{}
	db := &postgres[struct{}]{client: pool, tableName: "items"}
	tx, _ := newFake(inTx)

	require.NoError(t, db.Delete(t.Context(), "itm_1"))
	require.NoError(t, tx.Do(t.Context(), func(ctx context.Context) error {
		return db.Delete(ctx, "itm_2")
	}))

	assert.Equal(t, 1, pool.execs)
	assert.Equal(t, 1, inTx.execs)
}

func TestMissingRowIsNotFound(t *testing.T) {
	db := &postgres[struct{}]{client: &fakeTx{}, tableName: "items"}
	var q query.Query = SelectBuilder[struct{}](db, nil, "id")

	_, err := db.Select(t.Context(), q,
		func(r dbx.Row) (*struct{}, error) { return nil, r.Scan() })

	assert.ErrorIs(t, err, szerror.ErrNotFound)
	assert.NotErrorIs(t, err, pgx.ErrNoRows)
}

// uniqueTx a transaction whose writes break a unique index.
type uniqueTx struct {
	fakeTx
}

var _errUnique = &pgconn.PgError{
	Code: _uniqueViolation, ConstraintName: "items_name_btree_key",
}

func (*uniqueTx) Exec(context.Context, string,
	...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, _errUnique
}

func (*uniqueTx) QueryRow(context.Context, string, ...any) pgx.Row {
	return failedRow{err: _errUnique}
}

func TestUniqueViolationIsAlreadyExists(t *testing.T) {
	db := &postgres[struct{}]{client: &uniqueTx{}, tableName: "items"}

	_, insertErr := db.Insert(t.Context(),
		InsertBuilder(db, M{"name": "a"}))
	execErr := db.Delete(t.Context(), "itm_1")

	for _, err := range []error{insertErr, execErr} {
		assert.ErrorIs(t, err, szerror.ErrAlreadyExists)
		assert.ErrorContains(t, err, "items_name_btree_key")
	}
}

func TestAlreadyExistsKeepsOtherErrors(t *testing.T) {
	tests := []struct {
		name string
		give error
	}{
		{"no error", nil},
		{"other postgres error", &pgconn.PgError{Code: "23503"}},
		{"missing row", pgx.ErrNoRows},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.give, alreadyExists(tt.give))
		})
	}
}

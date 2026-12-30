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

package eventstore

import (
	"context"
	"errors"
	"testing"

	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fake a Source whose queries scan nothing, and fail with err.
type fake struct {
	Source
	err error
}

func (f fake) Rows(_ context.Context, _ query.Query,
	scan func(dbx.Rows) error) error {
	if f.err != nil {
		return f.err
	}

	return scan(nil)
}

func (f fake) Row(_ context.Context, _ query.Query,
	scan func(dbx.Row) error) error {
	if f.err != nil {
		return f.err
	}

	return scan(nil)
}

func TestCollect(t *testing.T) {
	rows, err := Collect(context.Background(), fake{}, nil,
		func(dbx.Rows) ([]*int, error) { return []*int{new(int)}, nil })

	require.NoError(t, err)
	assert.Len(t, rows, 1)
}

func TestCollectError(t *testing.T) {
	want := errors.New("down")

	_, err := Collect(context.Background(), fake{err: want}, nil,
		func(dbx.Rows) ([]*int, error) { return nil, nil })

	assert.ErrorIs(t, err, want)
}

func TestOne(t *testing.T) {
	one, err := One(context.Background(), fake{}, nil,
		func(dbx.Row) (*int, error) { return new(int), nil })

	require.NoError(t, err)
	assert.NotNil(t, one)
}

func TestOneError(t *testing.T) {
	want := errors.New("gone")

	_, err := One(context.Background(), fake{}, nil,
		func(dbx.Row) (*int, error) { return nil, want })

	assert.ErrorIs(t, err, want)
}

// numbers the rows of one number each, then err.
type numbers struct {
	left []int
	err  error
}

func (n *numbers) Next() bool { return len(n.left) > 0 }
func (n *numbers) Err() error { return n.err }

func (n *numbers) Scan(dest ...any) error {
	*dest[0].(*int), n.left = n.left[0], n.left[1:]

	return nil
}

func TestScanEach(t *testing.T) {
	errRows, errScan := errors.New("rows"), errors.New("scan")
	tests := []struct {
		name     string
		giveRows numbers
		giveScan error
		want     []int
		wantErr  error
	}{
		{name: "none"},
		{name: "each its own", giveRows: numbers{left: []int{1, 2}},
			want: []int{1, 2}},
		{name: "rows cut", giveRows: numbers{left: []int{1}, err: errRows},
			want: []int{1}, wantErr: errRows},
		{name: "scan fails", giveRows: numbers{left: []int{1}},
			giveScan: errScan, wantErr: errScan},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ScanEach(&tt.giveRows, func(n *int) error {
				return errors.Join(tt.giveRows.Scan(n), tt.giveScan)
			})

			require.ErrorIs(t, err, tt.wantErr)
			var values []int
			for _, n := range got {
				values = append(values, *n)
			}
			assert.Equal(t, tt.want, values)
		})
	}
}

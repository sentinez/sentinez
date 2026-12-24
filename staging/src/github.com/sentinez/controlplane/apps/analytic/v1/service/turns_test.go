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

package analyticsvc

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sentinez/controlplane/pkg/eventfilter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func one(context.Context) (int, error) { return 1, nil }

func TestInTurnReleases(t *testing.T) {
	turn := newTurns(1, time.Minute)
	errQuery := errors.New("query")

	_, err := inTurn(t.Context(), turn,
		func(context.Context) (int, error) { return 0, errQuery })
	require.ErrorIs(t, err, errQuery)

	got, err := inTurn(t.Context(), turn, one)
	require.NoError(t, err)
	assert.Equal(t, 1, got)
}

func TestInTurnTimesOut(t *testing.T) {
	turn := newTurns(1, 10*time.Millisecond)

	_, err := inTurn(t.Context(), turn,
		func(ctx context.Context) (int, error) {
			<-ctx.Done()
			return 0, ctx.Err()
		})
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestInTurnWaitsForItsTurn(t *testing.T) {
	turn := newTurns(1, 10*time.Millisecond)
	require.True(t, turn.sem.TryAcquire(1))

	_, err := inTurn(t.Context(), turn,
		func(context.Context) (int, error) {
			t.Error("query ran without a turn")
			return 0, nil
		})
	require.ErrorIs(t, err, context.DeadlineExceeded)

	turn.sem.Release(1)
	_, err = inTurn(t.Context(), turn, one)
	require.NoError(t, err)
}

func TestReadError(t *testing.T) {
	tests := []struct {
		name string
		give error
		want codes.Code
	}{
		{"too long", context.DeadlineExceeded, codes.DeadlineExceeded},
		{"unknown field", eventfilter.ErrUnknownField,
			codes.InvalidArgument},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, status.Code(readError(tt.give, "chart")))
		})
	}
}

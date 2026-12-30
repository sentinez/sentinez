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

// Package dbxtest helps the tests of dbx: a Transactor of no database, and
// the config of a live one.
package dbxtest

import (
	"context"
	"os"
	"testing"

	"github.com/sentinez/common/szstorage/dbx"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

var _ dbx.Transactor = (*Recorder)(nil)

type txKey struct{}

// Recorder is a Transactor that counts how its transactions end.
type Recorder struct {
	Committed  int
	RolledBack int
}

// Do implements dbx.Transactor.
func (r *Recorder) Do(ctx context.Context,
	fn func(ctx context.Context) error) error {
	if InTx(ctx) {
		return fn(ctx)
	}

	if err := fn(context.WithValue(ctx, txKey{}, true)); err != nil {
		r.RolledBack++

		return err
	}
	r.Committed++

	return nil
}

// InTx whether ctx is that of a transaction of a Recorder: what a mocked
// repository is called with when it joins one.
func InTx(ctx context.Context) bool {
	return ctx.Value(txKey{}) != nil
}

// LiveConfig the config of the database of SZ_TEST_PG_URI: t is skipped
// without.
func LiveConfig(t testing.TB) *settingpb.Config {
	t.Helper()

	uri := os.Getenv("SZ_TEST_PG_URI")
	if uri == "" {
		t.Skip("SZ_TEST_PG_URI is not set")
	}

	return &settingpb.Config{
		Flag: &settingpb.Flag{EnvMode: "dev"},
		Env: map[string]string{
			settingpb.Sz_SZ_POSTGRES_URI.String(): uri,
		},
	}
}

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

// Package postgres is the dbx.Platform of PostgreSQL: its connections,
// transactions, DDL and SQL dialect, on one pool shared by every table.
package postgres

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sentinez/common/szstorage/dbx"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

// Name the name of the platform.
const Name = "postgres"

var _ dbx.Platform = (*Platform)(nil)

var (
	_poolMu sync.Mutex
	_pool   atomic.Pointer[pgxpool.Pool]
)

// pool what a Platform runs on: a *pgxpool.Pool.
type pool interface {
	client
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Platform the dbx.Platform of the database of a config.
type Platform struct {
	conf *settingpb.Config
	pool func() (pool, error)
}

// New returns the Platform of the database of conf; the pool is opened on
// first use.
func New(conf *settingpb.Config) *Platform {
	return &Platform{conf: conf, pool: func() (pool, error) {
		opened, err := getConnPool(conf)
		if err != nil {
			return nil, err
		}

		return opened, nil
	}}
}

// Name implements dbx.Platform.
func (p *Platform) Name() string {
	return Name
}

// Dialect implements dbx.Platform.
func (p *Platform) Dialect() dbx.Dialect {
	return Dialect{}
}

// Conn implements dbx.Platform.
func (p *Platform) Conn() dbx.Conn {
	return conn{platform: p}
}

// Table implements dbx.Platform.
func (p *Platform) Table(name dbx.Table) (dbx.Table, error) {
	return dbx.QualifiedTable(p.conf, name)
}

// Sync implements dbx.Platform.
func (p *Platform) Sync(ctx context.Context,
	table dbx.Table, schema dbx.Schema) error {
	return syncSchema(ctx, p.Conn(), table, schema)
}

// getConnPool returns the pool shared by every table, opened once; the
// lock is only taken until it is.
func getConnPool(conf *settingpb.Config) (*pgxpool.Pool, error) {
	if opened := _pool.Load(); opened != nil {
		return opened, nil
	}

	_poolMu.Lock()
	defer _poolMu.Unlock()

	if opened := _pool.Load(); opened != nil {
		return opened, nil
	}

	opened, err := pgxpool.New(
		context.Background(), conf.Get(settingpb.Sz_SZ_POSTGRES_URI))
	if err != nil {
		return nil, err
	}

	_pool.Store(opened)

	return opened, nil
}

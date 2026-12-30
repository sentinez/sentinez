// Copyright 2025 Duc-Hung Ho.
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

// Package centraldatafac builds centraldata services and handlers.
package centraldatafac

import (
	"context"
	"fmt"
	"time"

	"github.com/sentinez/common/szstorage/dbx/platform/engines"
	"github.com/sentinez/common/szstorage/dbx/platform/postgres"
	centraldatahdl "github.com/sentinez/controlplane/apps/centraldata/v1/handler"
	centraldatarepos "github.com/sentinez/controlplane/apps/centraldata/v1/repos"
	memrepo "github.com/sentinez/controlplane/apps/centraldata/v1/repos/memory"
	pgrepo "github.com/sentinez/controlplane/apps/centraldata/v1/repos/postgres"
	centraldatasvc "github.com/sentinez/controlplane/apps/centraldata/v1/service"
	centraldatapb "github.com/sentinez/sentinez/api/proto/sentinez/apps/centraldata/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

const (
	// Channel the postgres channel the synced tables notify.
	Channel postgres.Channel = "sentinez_centraldata"

	_openTimeout = 30 * time.Second
)

// NewDefaultService returns the centraldata service backed by memory,
// streaming the tables named by SZ_SYNC_TABLES (all those synced by
// default).
func NewDefaultService(
	conf *settingpb.Config,
) (*centraldatasvc.CentralDataService, error) {
	tables, err := pgrepo.Parse(conf.Get(settingpb.Sz_SZ_SYNC_TABLES))
	if err != nil {
		return nil, err
	}

	memory, err := memrepo.New()
	if err != nil {
		return nil, err
	}

	return centraldatasvc.New(conf, memory, tables...), nil
}

// NewDefaultHandler returns the handler of service.
func NewDefaultHandler(
	service *centraldatasvc.CentralDataService,
) centraldatapb.CentralDataServiceServer {
	return centraldatahdl.New(service)
}

// NewSyncer returns the Syncer that keeps the memory of service equal to
// its tables in postgres, creating them and their triggers. It returns nil
// when no database is configured: the service then streams nothing.
func NewSyncer(conf *settingpb.Config,
	service *centraldatasvc.CentralDataService,
	publisher centraldatasvc.Publisher,
) (*centraldatasvc.Syncer, error) {
	if conf.Get(settingpb.Sz_SZ_POSTGRES_URI) == "" {
		return nil, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), _openTimeout)
	defer cancel()

	db, err := postgresOf(conf)
	if err != nil {
		return nil, err
	}

	tables, err := pgrepo.Open(ctx, db, service.Tables(), Channel)
	if err != nil {
		return nil, err
	}

	listen := func(
		ctx context.Context) (centraldatarepos.Subscription, error) {
		return pgrepo.Listen(ctx, db, service.Tables(), Channel)
	}

	return centraldatasvc.NewSyncer(service.Memory(), tables, listen,
		publisher, centraldatasvc.DefaultReconcile), nil
}

// postgresOf the platform of conf, which must be PostgreSQL: the syncer
// follows the tables by LISTEN / NOTIFY.
func postgresOf(conf *settingpb.Config) (*postgres.Platform, error) {
	p, err := engines.Open(conf)
	if err != nil {
		return nil, err
	}

	db, ok := p.(*postgres.Platform)
	if !ok {
		return nil, fmt.Errorf("centraldata sync: unsupported platform %s",
			p.Name())
	}

	return db, nil
}

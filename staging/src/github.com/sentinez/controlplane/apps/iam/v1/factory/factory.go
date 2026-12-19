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

package iamfac

import (
	"context"
	"time"

	consolefac "github.com/sentinez/controlplane/apps/console/v1/factory"
	memberrepo "github.com/sentinez/controlplane/apps/console/v1/repos/members"
	greeterfac "github.com/sentinez/controlplane/apps/greeter/v1/factory"
	iamhdl "github.com/sentinez/controlplane/apps/iam/v1/handler"
	accountrepo "github.com/sentinez/controlplane/apps/iam/v1/repos/accounts"
	ceremonyrepo "github.com/sentinez/controlplane/apps/iam/v1/repos/ceremonies"
	usersrepo "github.com/sentinez/controlplane/apps/iam/v1/repos/users"
	iamsvc "github.com/sentinez/controlplane/apps/iam/v1/service"
	"github.com/sentinez/controlplane/pkg/clients"
	"github.com/sentinez/pkg/szlog"
	"github.com/sentinez/pkg/szsecurity/szseal"
	"github.com/sentinez/pkg/szstorage/dbx/postgres"
	iampb "github.com/sentinez/sentinez/api/proto/sentinez/apps/iam/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

// _ceremonyTTL how long a passkey challenge waits for the authenticator.
const _ceremonyTTL = time.Hour

// nolint:funlen
func NewDefaultHandler(ctx context.Context, appConf *settingpb.Config,
) iampb.IdentityAccessManagementServiceServer {

	service := NewDefaultService(ctx, appConf)

	geeterCli := clients.NewLocalGreeter(
		greeterfac.NewDefaultHandler(appConf))

	return iamhdl.New(service, geeterCli)
}

func NewDefaultService(
	ctx context.Context, appConf *settingpb.Config) *iamsvc.IAMService {
	userrepos, err := usersrepo.New(ctx, appConf)
	if err != nil {
		szlog.Errorf("iamfactory: init user repo err=%v", err)
	}

	accountrepos, err := accountrepo.New(ctx, appConf)
	if err != nil {
		szlog.Errorf("iamfactory: init account repo err=%v", err)
	}

	memberrepos, err := memberrepo.New(ctx, appConf)
	if err != nil {
		szlog.Errorf("iamfactory: init member repo err=%v", err)
	}

	az, err := consolefac.NewAuthorizer(ctx, appConf)
	if err != nil {
		szlog.Errorf("iamfactory: init authorizer err=%v", err)
	}

	sealer, err := szseal.NewSealerFromEnv()
	if err != nil {
		szlog.Errorf("iamfactory: data key err=%v", err)
	}

	ceremonies, err := ceremonyrepo.New(ctx, appConf, sealer, _ceremonyTTL)
	if err != nil {
		szlog.Errorf("iamfactory: init passkey ceremony repo err=%v", err)
	}

	tx := postgres.NewTX(appConf)

	return iamsvc.New(
		appConf, tx, ceremonies, userrepos, accountrepos, memberrepos, az)
}

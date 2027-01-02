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

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szsecurity/seal"
	"github.com/sentinez/common/szstorage/dbx/platform/engines"
	greeterfac "github.com/sentinez/controlplane/apps/greeter/v1/factory"
	iamhdl "github.com/sentinez/controlplane/apps/iam/v1/handler"
	accountrepo "github.com/sentinez/controlplane/apps/iam/v1/repos/accounts"
	ceremonyrepo "github.com/sentinez/controlplane/apps/iam/v1/repos/ceremonies"
	usersrepo "github.com/sentinez/controlplane/apps/iam/v1/repos/users"
	iamsvc "github.com/sentinez/controlplane/apps/iam/v1/service"
	platformfac "github.com/sentinez/controlplane/apps/platform/v1/factory"
	memberrepo "github.com/sentinez/controlplane/apps/platform/v1/repos/members"
	"github.com/sentinez/controlplane/pkg/clients"
	iampb "github.com/sentinez/sentinez/api/proto/sentinez/apps/iam/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

// _ceremonyTTL how long a passkey challenge waits for the authenticator.
const _ceremonyTTL = time.Hour

// NewDefaultHandler initializes the IAM handler with its dependencies.
func NewDefaultHandler(ctx context.Context, appConf *settingpb.Config,
) (iampb.IdentityAccessManagementServiceServer, error) {

	service, err := NewDefaultService(ctx, appConf)
	if err != nil {
		return nil, err
	}

	return NewHandler(service, appConf), nil
}

// NewHandler returns the IAM handler of service.
func NewHandler(service *iamsvc.IAMService, appConf *settingpb.Config,
) iampb.IdentityAccessManagementServiceServer {
	geeterCli := clients.NewLocalGreeter(
		greeterfac.NewDefaultHandler(appConf))

	return iamhdl.New(service, geeterCli)
}

// NewDefaultService initializes the IAM service; an error only for an
// unknown database engine, the other failures are logged.
//
// nolint:funlen
func NewDefaultService(ctx context.Context,
	appConf *settingpb.Config) (*iamsvc.IAMService, error) {
	p, err := engines.Open(appConf)
	if err != nil {
		return nil, err
	}

	userrepos, err := usersrepo.New(ctx, p)
	if err != nil {
		szlog.Errorf("iamfactory: init user repo err=%v", err)
	}

	accountrepos, err := accountrepo.New(ctx, p)
	if err != nil {
		szlog.Errorf("iamfactory: init account repo err=%v", err)
	}

	memberrepos, err := memberrepo.New(ctx, p)
	if err != nil {
		szlog.Errorf("iamfactory: init member repo err=%v", err)
	}

	az, err := platformfac.NewAuthorizer(ctx, appConf)
	if err != nil {
		szlog.Errorf("iamfactory: init authorizer err=%v", err)
	}

	sealer, err := seal.NewSealerFromEnv()
	if err != nil {
		szlog.Errorf("iamfactory: data key err=%v", err)
	}

	ceremonies, err := ceremonyrepo.New(ctx, p, sealer, _ceremonyTTL)
	if err != nil {
		szlog.Errorf("iamfactory: init passkey ceremony repo err=%v", err)
	}

	return iamsvc.New(appConf, p, ceremonies,
		userrepos, accountrepos, memberrepos, az), nil
}

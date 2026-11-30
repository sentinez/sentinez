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

package iamrepos

import (
	"context"

	iampb "github.com/sentinez/sentinez/api/proto/sentinez/apps/iam/v1"
)

// nolint
type IAccount interface {
	Create(ctx context.Context, account *AccountX) (*AccountX, error)
	Update(ctx context.Context, account *AccountX) error
	Get(ctx context.Context, id string) (*AccountX, error)
	Delete(ctx context.Context, id string) error

	// extra methods

	GetByUsernameOrEmail(ctx context.Context, input string) (*AccountX, error)
	GetByProvider(ctx context.Context, provider iampb.Provider, input string) (*AccountX, error)
	GetByProviderUserId(ctx context.Context, provider iampb.Provider, providerUserId string) (*AccountX, error)
	GetByUserId(ctx context.Context, provider iampb.Provider, userId string) (*AccountX, error)
	DeleteByUserId(ctx context.Context, userId string) error
	List(ctx context.Context, req *iampb.ListAccountsRequest) (*iampb.ListAccountsResponse, error)
}

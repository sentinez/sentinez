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

package authz

import (
	"context"

	"github.com/sentinez/common/szerror"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

// OwnedRow is a row that belongs to a resource.
type OwnedRow interface {
	GetOwner() *typepb.Owner
}

// NewOwner checks the caller may call the method on the resource and
// returns the owner of a new row of it, its tenant that of the resource: a
// tenant of the request is not trusted.
func (a *Authorizer) NewOwner(ctx context.Context,
	resourceId string) (*typepb.Owner, error) {

	resource, err := a.RequireResource(ctx, resourceId)
	if err != nil {
		return nil, err
	}

	return &typepb.Owner{
		ResourceId: resource.GetId(),
		TenantId:   resource.GetTenantId(),
	}, nil
}

// Owned reads the row id with get, NotFound if there is none, and checks
// the caller may call the method in the tenant of its resource; what names
// the row in the error.
func Owned[M OwnedRow](ctx context.Context, a *Authorizer,
	get func(context.Context, string) (M, error), what, id string,
) (M, error) {

	var none M

	row, err := get(ctx, id)
	if szerror.IsNotFound(err) {
		return none, szerror.StatusNotFoundF("%s not found: id=%s", what, id)
	}
	if err != nil {
		return none, err
	}

	if err = a.RequireOwner(ctx, row.GetOwner()); err != nil {
		return none, err
	}

	return row, nil
}

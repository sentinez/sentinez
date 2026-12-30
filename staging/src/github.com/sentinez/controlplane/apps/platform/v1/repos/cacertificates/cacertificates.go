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

package cacertrepo

import (
	"context"
	"fmt"

	"github.com/sentinez/common/szdef/prefix"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szrand"
	"github.com/sentinez/common/szsecurity/seal"
	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/sqlb"
	platformrepos "github.com/sentinez/controlplane/apps/platform/v1/repos"
	"github.com/sentinez/controlplane/pkg/schema"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

var _ platformrepos.ICaCertificate = (*CaCertificates)(nil)

// New creates the repository backed by Postgres; sealer seals the pem and
// the private key before they are stored.
func New(ctx context.Context, p dbx.Platform,
	sealer *seal.Sealer) (platformrepos.ICaCertificate, error) {

	storage, err := sqlb.Open[platformpb.CaCertificate](
		ctx,
		p,
		schema.PlatformCaCertificates(),
	)
	if err != nil {
		return nil, err
	}

	return &CaCertificates{storage: storage, sealer: sealer}, nil
}

type CaCertificates struct {
	storage dbx.Database[platformpb.CaCertificate]
	sealer  *seal.Sealer
}

// Create implements ICaCertificate. The returned certificate has its id, and
// no private key.
func (r *CaCertificates) Create(ctx context.Context,
	cert *platformpb.CaCertificate) (*platformpb.CaCertificate, error) {

	cert.Id = szrand.NewUUID(prefix.CaCertificate)

	values, err := r.insertValues(cert)
	if err != nil {
		return nil, err
	}

	query := sqlb.InsertBuilder(r.storage, values)
	if _, err = r.storage.Insert(ctx, query); err != nil {
		return nil, err
	}

	hideKey(cert)

	return cert, nil
}

// insertValues are the columns of cert, with its secrets sealed for its id.
func (r *CaCertificates) insertValues(
	cert *platformpb.CaCertificate) (sqlb.M, error) {

	pem, err := r.sealer.Seal(cert.GetPem(), cert.GetId())
	if err != nil {
		return nil, fmt.Errorf("seal pem: %w", err)
	}

	// no key is stored as is, rather than as the seal of nothing
	var key string
	if cert.GetPrivateKey() != "" {
		key, err = r.sealer.Seal(cert.GetPrivateKey(), cert.GetId())
		if err != nil {
			return nil, fmt.Errorf("seal private key: %w", err)
		}
	}

	return plainValues(cert, pem, key), nil
}

func plainValues(
	cert *platformpb.CaCertificate, pem, key string) sqlb.M {

	owner := cert.GetOwner()

	return sqlb.M{
		platformpb.CaCertificate_Id:                cert.GetId(),
		platformpb.CaCertificate_Name:              cert.GetName(),
		platformpb.CaCertificate_Description:       cert.GetDescription(),
		platformpb.CaCertificate_Usage:             int32(cert.GetUsage()),
		platformpb.CaCertificate_Status:            int32(cert.GetStatus()),
		platformpb.CaCertificate_Pem:               pem,
		platformpb.CaCertificate_PrivateKey:        key,
		platformpb.CaCertificate_Subject:           cert.GetSubject(),
		platformpb.CaCertificate_Issuer:            cert.GetIssuer(),
		platformpb.CaCertificate_Provider:          cert.GetProvider(),
		platformpb.CaCertificate_SerialNumber:      cert.GetSerialNumber(),
		platformpb.CaCertificate_FingerprintSha256: cert.GetFingerprintSha256(),
		platformpb.CaCertificate_NotBefore: cert.GetNotBefore().
			AsTime(),
		platformpb.CaCertificate_NotAfter:        cert.GetNotAfter().AsTime(),
		platformpb.CaCertificate_SelfSigned:      cert.GetSelfSigned(),
		platformpb.CaCertificate_OwnerResourceId: owner.GetResourceId(),
		platformpb.CaCertificate_OwnerTenantId:   owner.GetTenantId(),
	}
}

// Delete implements ICaCertificate.
func (r *CaCertificates) Delete(ctx context.Context, id string) error {
	return r.storage.Delete(ctx, id)
}

// Get implements ICaCertificate.
func (r *CaCertificates) Get(
	ctx context.Context, id string) (*platformpb.CaCertificate, error) {

	builder := r.selectQuery(nil).
		Where(sqlb.Eq{platformpb.CaCertificate_Id: id})

	cert, err := r.storage.Select(ctx, builder,
		platformpb.ScanOneCaCertificate)
	if err != nil {
		return nil, err
	}

	if err = r.open(cert); err != nil {
		return nil, err
	}

	return cert, nil
}

// List implements ICaCertificate.
func (r *CaCertificates) List(ctx context.Context,
	req *platformpb.ListCaCertificateRequest,
) (*platformpb.ListCaCertificateResponse, error) {

	conds := listConditions(req)

	certs, err := r.rows(ctx, req.GetPage(), conds)
	if err != nil {
		return nil, err
	}

	var total int64
	if req.GetPage().GetTotal() {
		total, err = r.total(ctx, conds)
		if err != nil {
			return nil, err
		}
	}

	return &platformpb.ListCaCertificateResponse{
		CaCertificates: certs,
		Total:          total,
	}, nil
}

// rows reads the page of certificates matching conds, with their secrets
// unsealed.
func (r *CaCertificates) rows(ctx context.Context, page *typepb.Pages,
	conds []sqlb.Sqlizer) ([]*platformpb.CaCertificate, error) {

	builder := r.selectQuery(page)
	for _, cond := range conds {
		builder = builder.Where(cond)
	}

	query, args, err := builder.ToSql()
	if err != nil {
		return nil, err
	}
	szlog.Debug("[cacertificates] query: ", query, " args: ", args)

	certs, err := r.storage.CollectRows(
		ctx, builder, platformpb.ScanCaCertificate)
	if err != nil {
		return nil, err
	}

	for _, cert := range certs {
		if err = r.open(cert); err != nil {
			return nil, err
		}
	}

	return certs, nil
}

// open unseals the pem of cert, which has been read from the database. The
// private key stays sealed: nothing reads it back, so it is not unsealed.
func (r *CaCertificates) open(cert *platformpb.CaCertificate) error {
	pem, err := r.sealer.Open(cert.GetPem(), cert.GetId())
	if err != nil {
		return fmt.Errorf("open pem of %s: %w", cert.GetId(), err)
	}

	cert.Pem = pem
	hideKey(cert)

	return nil
}

// hideKey leaves cert with the flag of its private key and not the key.
func hideKey(cert *platformpb.CaCertificate) {
	cert.HasPrivateKey = cert.GetPrivateKey() != ""
	cert.PrivateKey = ""
}

// listConditions maps the filters of the request to WHERE conditions,
// all of them must match.
func listConditions(req *platformpb.ListCaCertificateRequest) []sqlb.Sqlizer {
	var conds []sqlb.Sqlizer

	// a slice becomes owner_resource_id IN (...)
	if ids := req.GetResourceIds(); len(ids) != 0 {
		conds = append(conds,
			sqlb.Eq{platformpb.CaCertificate_OwnerResourceId: ids})
	}

	if usage := req.GetUsage(); usage !=
		platformpb.CaCertificateUsage_CA_CERTIFICATE_USAGE_UNSPECIFIED {
		conds = append(conds,
			sqlb.Eq{platformpb.CaCertificate_Usage: int32(usage)})
	}

	if fp := req.GetFingerprintSha256(); fp != "" {
		conds = append(conds,
			sqlb.Eq{platformpb.CaCertificate_FingerprintSha256: fp})
	}

	if provider := req.GetProvider(); provider != "" {
		conds = append(conds,
			sqlb.Eq{platformpb.CaCertificate_Provider: provider})
	}

	return conds
}

// total counts the rows matching the list conditions.
func (r *CaCertificates) total(
	ctx context.Context, conds []sqlb.Sqlizer,
) (int64, error) {
	builder := sqlb.CountBuilder(r.storage)
	for _, cond := range conds {
		builder = builder.Where(cond)
	}

	var total int64
	if err := r.storage.Query(ctx, builder, &total); err != nil {
		return 0, err
	}

	return total, nil
}

func (r *CaCertificates) selectQuery(page *typepb.Pages) sqlb.SelectStmt {
	return sqlb.SelectBuilder(r.storage, page,
		platformpb.CaCertificateColumns()...)
}

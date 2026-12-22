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

package platformrepos

import (
	"context"

	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
)

// ICaCertificate stores the CA certificates of the resources. A certificate
// is immutable once stored, so there is no Update: to change one, delete it
// and create it again.
//
// The pem and the private key are sealed in the database. The pem comes
// back in clear; the private key never comes back: a certificate comes out
// with has_private_key only, and nothing but the repo can unseal the key.
//
//nolint:lll
type ICaCertificate interface {
	Create(ctx context.Context, cert *platformpb.CaCertificate) (*platformpb.CaCertificate, error)
	Get(ctx context.Context, id string) (*platformpb.CaCertificate, error)
	Delete(ctx context.Context, id string) error

	List(ctx context.Context, req *platformpb.ListCaCertificateRequest) (*platformpb.ListCaCertificateResponse, error)
}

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

// ICeremony keeps the passkey ceremonies under their id, the session id
// given to the client, for a limited time. It is shared by the replicas of
// the api server: the response may reach another one than the challenge.
type ICeremony interface {
	// Save keeps c under id until the time to live of the store.
	Save(ctx context.Context, id string, c *iampb.PasskeyCeremony) error
	// Take returns the ceremony saved under id and forgets it, so a
	// ceremony is finished at most once: szerror.ErrNotFound when there
	// is none, or it expired.
	Take(ctx context.Context, id string) (*iampb.PasskeyCeremony, error)
}

// Copyright 2025 Sentinéz Labs.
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

package dmzproxy

import (
	"github.com/sentinez/core/szhttp/chains"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/handlers"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space"
	"github.com/sentinez/sentinez/pkg/option"
)

// NewHandler builds the edge chain reading spaces; opts configure every
// plugin (see option.WithExporter, option.WithSecretKey). The chain is
// closed by the caller once it stops serving.
func NewHandler(
	spaces *space.Registry, opts ...option.Option) (*chains.Chain, error) {

	return handlers.New(spaces, opts...)
}

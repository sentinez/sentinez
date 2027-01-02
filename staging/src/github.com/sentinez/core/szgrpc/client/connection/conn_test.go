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

package connection_test

import (
	"testing"

	"github.com/sentinez/core/szgrpc/client/connection"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/resolver"
	"google.golang.org/grpc/resolver/manual"
)

func TestConnWith_NoServiceConfigFromResolver(t *testing.T) {
	disabled := make(chan bool, 1)
	r := manual.NewBuilderWithScheme("test")
	r.BuildCallback = func(_ resolver.Target, _ resolver.ClientConn,
		opts resolver.BuildOptions) {
		disabled <- opts.DisableServiceConfig
	}

	conn, err := connection.ConnWith("test:///edge", grpc.WithResolvers(r),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	conn.Connect()
	assert.True(t, <-disabled)
}

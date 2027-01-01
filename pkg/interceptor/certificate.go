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

package interceptor

import (
	"fmt"

	"github.com/sentinez/core/szgrpc/client/connection"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"google.golang.org/grpc"
)

// CertificateOptions the options of a server whose calls authorize checks
// by the certificate of the client (PeerCommonName): the internal mTLS of
// conf, then authorize; none without it, for a server on loopback.
func CertificateOptions(conf *settingpb.Config,
	authorize grpc.UnaryServerInterceptor) ([]grpc.ServerOption, error) {
	tls := connection.TLSFromConfig(conf)
	if !tls.Enabled() {
		return nil, nil
	}

	opts, err := tls.ServerOptions()
	if err != nil {
		return nil, fmt.Errorf("grpc tls: %w", err)
	}

	return append(opts, grpc.ChainUnaryInterceptor(authorize)), nil
}

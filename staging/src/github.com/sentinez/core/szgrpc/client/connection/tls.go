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

package connection

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"

	"github.com/sentinez/common/sznet"
	szuri "github.com/sentinez/common/sznet/uri"
	sztls "github.com/sentinez/common/szsecurity/tls"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

// ErrNeedsTLS an address off loopback, without the internal mTLS.
var ErrNeedsTLS = errors.New("off loopback it requires SZ_TLS_CA, " +
	"SZ_TLS_CERT and SZ_TLS_KEY")

var errNoTLS = errors.New("https needs SZ_TLS_CA, SZ_TLS_CERT and SZ_TLS_KEY")

// TLS the PEM files of a service of the internal mTLS: the internal CA
// and the certificate and key this service presents.
type TLS struct {
	CAFile   string
	CertFile string
	KeyFile  string
}

// TLSFromConfig the files of SZ_TLS_CA, SZ_TLS_CERT and SZ_TLS_KEY.
func TLSFromConfig(conf *settingpb.Config) TLS {
	return TLS(sztls.FilesOf(conf))
}

// Enabled reports whether any file is set; unset means plaintext.
func (t TLS) Enabled() bool {
	return sztls.Files(t).Enabled()
}

// ServerCredentials the credentials of a server that requires a client
// certificate signed by the internal CA.
func (t TLS) ServerCredentials() (credentials.TransportCredentials, error) {
	conf, err := t.config()
	if err != nil {
		return nil, err
	}

	conf.ClientAuth = tls.RequireAndVerifyClientCert
	conf.ClientCAs = conf.RootCAs
	conf.RootCAs = nil

	return credentials.NewTLS(conf), nil
}

// ClientCredentials the credentials of a client that presents its
// certificate and trusts only servers of the internal CA. serverName is
// the name the server certificate is verified against.
func (t TLS) ClientCredentials(
	serverName string) (credentials.TransportCredentials, error) {

	conf, err := t.config()
	if err != nil {
		return nil, err
	}

	conf.ServerName = serverName

	return credentials.NewTLS(conf), nil
}

// config the TLS 1.3 configuration holding the certificate and the CA.
func (t TLS) config() (*tls.Config, error) {
	return sztls.Files(t).Config()
}

// CheckAddress fails for an addr, host:port, other than a loopback IP when
// t is not enabled: whoever is on the way would read the calls, or make
// them.
func (t TLS) CheckAddress(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}

	if !t.Enabled() && !sznet.IsLoopback(host) {
		return fmt.Errorf("%s: %w", addr, ErrNeedsTLS)
	}

	return nil
}

// ForURI the address of the service at uri, http(s)://host:port, and the
// TLS to reach it with: t for https, none for http.
func (t TLS) ForURI(uri string) (string, TLS, error) {
	u, err := szuri.Parse(uri)
	if err != nil {
		return "", TLS{}, err
	}

	secure, err := u.Secure("http", "https")
	if err != nil {
		return "", TLS{}, err
	}

	host, err := u.Host()
	if err != nil {
		return "", TLS{}, err
	}

	if !secure {
		return host, TLS{}, nil
	}

	if !t.Enabled() {
		return "", TLS{}, errNoTLS
	}

	return host, t, nil
}

// ServerOptions the options of a server: the internal mTLS when t is
// enabled, else none.
func (t TLS) ServerOptions() ([]grpc.ServerOption, error) {
	if !t.Enabled() {
		return nil, nil
	}

	creds, err := t.ServerCredentials()
	if err != nil {
		return nil, err
	}

	return []grpc.ServerOption{grpc.Creds(creds)}, nil
}

// DialOptions the options of a client conn: the internal mTLS when t is
// enabled, else plaintext.
func (t TLS) DialOptions(serverName string) ([]grpc.DialOption, error) {
	if !t.Enabled() {
		return []grpc.DialOption{
			grpc.WithTransportCredentials(insecure.NewCredentials()),
		}, nil
	}

	creds, err := t.ClientCredentials(serverName)
	if err != nil {
		return nil, err
	}

	return []grpc.DialOption{grpc.WithTransportCredentials(creds)}, nil
}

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

package passkey

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/sentinez/common/szdef/code"
	"github.com/sentinez/common/szlog"
	iampb "github.com/sentinez/sentinez/api/proto/sentinez/apps/iam/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

// NewCeremony returns the ceremony of the challenge session ss, which
// registers reg; reg is nil for a sign-in.
func NewCeremony(ss *webauthn.SessionData,
	reg *iampb.PasskeyRegistration) (*iampb.PasskeyCeremony, error) {
	session, err := json.Marshal(ss)
	if err != nil {
		return nil, fmt.Errorf("marshal passkey session: %w", err)
	}

	return &iampb.PasskeyCeremony{Session: session, Registration: reg}, nil
}

// Session returns the challenge session of c.
func Session(c *iampb.PasskeyCeremony) (*webauthn.SessionData, error) {
	var ss webauthn.SessionData
	if err := json.Unmarshal(c.GetSession(), &ss); err != nil {
		return nil, fmt.Errorf("unmarshal passkey session: %w", err)
	}

	return &ss, nil
}

// ClientOrigins returns the origins of the clients (the console) from
// SZ_CLIENT_ORIGIN: one, or several separated by commas.
func ClientOrigins(config *settingpb.Config) []string {
	var origins []string
	for origin := range strings.SplitSeq(
		config.Get(settingpb.Sz_SZ_CLIENT_ORIGIN), ",") {

		origin = strings.TrimRight(strings.TrimSpace(origin), "/")
		if origin != "" {
			origins = append(origins, origin)
		}
	}

	return origins
}

func NewWebAuthn(config *settingpb.Config) *webauthn.WebAuthn {
	wconfig := &webauthn.Config{
		// Display Name for your site
		RPDisplayName: code.Name,
		// Generally the FQDN for your site
		RPID: config.Get(settingpb.Sz_SZ_HOSTNAME),
		// The origin URLs allowed for WebAuthn
		RPOrigins: ClientOrigins(config),
	}

	wauth, err := webauthn.New(wconfig)
	if err != nil {
		szlog.Errorf("[PASSKEY] error when create webauthn: %v", err)
	}

	return wauth
}

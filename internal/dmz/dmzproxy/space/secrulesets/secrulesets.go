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

// Package secrulesets builds the WAF of a namespace: the OWASP CRS of its
// ruleset setting.
package secrulesets

import (
	"fmt"
	"io/fs"

	"github.com/corazawaf/coraza/v3"
	"github.com/sentinez/defense/szcrs"
	"github.com/sentinez/defense/szmodsec/catalog"
	"github.com/sentinez/sentinez"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

// Build the WAF of setting; nil when setting runs no CRS: the request then
// skips the WAF.
func Build(setting *secpb.Setting) (coraza.WAF, error) {
	if !runsCrs(setting) {
		return nil, nil
	}

	return newWAF(setting.GetCrs())
}

// runsCrs reports whether the edge runs the OWASP CRS of setting: it is
// active, its provider is OWASP (unset = OWASP) and its engine is on.
func runsCrs(setting *secpb.Setting) bool {
	if setting.GetStatus() != typepb.Status_STATUS_ACTIVE {
		return false
	}

	switch setting.GetProvider() {
	case secpb.Provider_PROVIDER_UNSPECIFIED,
		secpb.Provider_PROVIDER_OWASP:
		return szcrs.Enabled(setting.GetCrs())
	}

	return false
}

// newWAF builds the coraza.WAF of crs from the embedded CRS of its
// version.
func newWAF(crs *secpb.Crs) (coraza.WAF, error) {
	rootFs, err := crsMap(crs.GetVersion())
	if err != nil {
		return nil, err
	}

	return szcrs.NewWAF(rootFs, crs)
}

// crsMap the files the rules of version read, embedded in the binary.
func crsMap(version secpb.CRSVersion) (fs.FS, error) {
	switch catalog.Resolve(version) {
	case secpb.CRSVersion_CRS_VERSION_V4_16_0:
		return sentinez.WAF4160(), nil
	case secpb.CRSVersion_CRS_VERSION_V4_17_0:
		return sentinez.WAF4170(), nil
	}

	return nil, fmt.Errorf("waf: ruleset version invalid")
}

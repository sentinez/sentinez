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

package secrulesets

import (
	"fmt"
	"io/fs"
	"sync"

	"github.com/corazawaf/coraza/v3"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szsync"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/defense/szcrs"
	"github.com/sentinez/defense/szmodsec/catalog"
	"github.com/sentinez/sentinez"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/econtext"
)

var (
	_once         sync.Once
	_rulesetsInst *Rulesets
)

func New() *Rulesets {
	_once.Do(func() {
		_rulesetsInst = &Rulesets{
			space: szsync.NewMap[string, coraza.WAF](),
		}
	})

	return _rulesetsInst
}

type Rulesets struct {
	// key: namespace, the resource domain of the server (dev.sentinez.vn)
	space *szsync.Map[string, coraza.WAF]
}

// Store replaces the WAF of namespace with Build of setting. A WAF that
// fails to build leaves the previous one in place.
func (rs *Rulesets) Store(
	namespace string, setting *secpb.Setting,
) error {

	if rs == nil {
		return nil
	}

	waf, err := Build(setting)
	if err != nil {
		return err
	}

	rs.Swap(namespace, waf)

	return nil
}

// Build the WAF of setting, stored nowhere; nil when setting runs no CRS:
// the request then skips the WAF.
func Build(setting *secpb.Setting) (coraza.WAF, error) {
	if !runsCrs(setting) {
		return nil, nil
	}

	return newWAF(setting.GetCrs())
}

// Swap replaces the WAF of namespace with waf, built by Build; nil
// removes it.
func (rs *Rulesets) Swap(namespace string, waf coraza.WAF) {
	if rs == nil {
		return
	}

	if waf == nil {
		rs.space.Delete(namespace)
		return
	}

	rs.space.Store(namespace, waf)
	szlog.Infof("edge: WAF initialized successfully, ns=%s", namespace)
}

func (rs *Rulesets) Load(namespace string) (coraza.WAF, bool) {
	if rs == nil {
		return nil, false
	}

	value, ok := rs.space.Load(namespace)
	if !ok {
		return nil, false
	}

	return value, true
}

func (rs *Rulesets) LoadContext(ctx szhttp.Context) (coraza.WAF, bool) {
	if rs == nil {
		return nil, false
	}

	ns := econtext.Extra(ctx).GetNamespace()
	// checked first: boxing ns allocates, logged or not
	if szlog.Enabled(szlog.LevelDebug) {
		szlog.Debugf("edge: namespace: hit WAF cached %s", ns)
	}

	return rs.Load(ns)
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

// Delete removes what namespace holds.
func (rs *Rulesets) Delete(namespace string) {
	if rs == nil {
		return
	}

	rs.space.Delete(namespace)
}

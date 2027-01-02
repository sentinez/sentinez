// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package space

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sentinez/common/szdef/normalize"
	"github.com/sentinez/common/szdef/proxyconfig"
	"github.com/sentinez/defense/szrule"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	_srcPath = secpb.FieldSource_FIELD_SOURCE_PATH
	_srcIP   = secpb.FieldSource_FIELD_SOURCE_IP
)

// TestCheckConditions a setting whose condition would never match is
// refused.
func TestCheckConditions(t *testing.T) {
	tests := []struct {
		name    string
		give    *secpb.Expression
		wantErr error
	}{
		{"invalid regex", exprOf(condRule(_srcPath,
			secpb.Operator_OPERATOR_MATCHES, "(")),
			szrule.ErrInvalidCondition},
		{"ip contains", exprOf(condRule(_srcIP,
			secpb.Operator_OPERATOR_CONTAINS, "10.")),
			szrule.ErrInvalidCondition},
		{"invalid prefix", exprOf(condRule(_srcIP,
			secpb.Operator_OPERATOR_EQ, "10.0.0.0/33")),
			szrule.ErrInvalidCondition},
		{"path in a scalar", exprOf(condRule(_srcPath,
			secpb.Operator_OPERATOR_IN, "/a")),
			szrule.ErrInvalidCondition},
		{"valid", exprOf(condRule(_srcPath,
			secpb.Operator_OPERATOR_EQ, "/a")), nil},
		{"none", nil, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := namedSetting("rsrc_1", "check.example", "")
			st.Ingress.Resource.Namespace = "check.example"
			st.Security = &edgepb.Security{Secrules: []*secpb.SecRule{
				{Id: "srule_1", Name: "a", Status: 1, Expr: tt.give},
			}}

			err := newSyncRegistry().Check(st, nil)
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

// TestCheckExpressions the rules of every kind are checked.
//
//nolint:funlen
func TestCheckExpressions(t *testing.T) {
	bad := exprOf(condRule(_srcIP, secpb.Operator_OPERATOR_CONTAINS, "10."))
	sec := func(s *edgepb.Security) *edgepb.Setting {
		return &edgepb.Setting{Security: s}
	}
	crs := func(c *secpb.Crs) *edgepb.Setting {
		return sec(&edgepb.Security{Ruleset: &secpb.Setting{Crs: c}})
	}
	dlv := func(d *edgepb.Delivery) *edgepb.Setting {
		return &edgepb.Setting{Delivery: d}
	}

	tests := []struct {
		name string
		give *edgepb.Setting
	}{
		{"secrule a", sec(&edgepb.Security{
			Secrules: []*secpb.SecRule{{Name: "a", Expr: bad}}})},
		{"rate limit #2", sec(&edgepb.Security{
			Limiters: []*secpb.RateLimit{{}, {Expr: bad}}})},
		{"ruleset exclusion #1", crs(&secpb.Crs{
			Exclusions: []*secpb.Exclusion{{Expr: bad}}})},
		{"ruleset override #1", crs(&secpb.Crs{
			Overrides: []*secpb.RuleOverride{{Expr: bad}}})},
		{"cdn rule a", dlv(&edgepb.Delivery{Cdn: []*deliverypb.CDN{
			{}, {Rule: &deliverypb.CDNRule{Name: "a", Expr: bad}}}})},
		{"waiting room a", dlv(&edgepb.Delivery{
			WaitingRooms: []*deliverypb.WaitingRoomRule{
				{Name: "a", Expr: bad}}})},
		{"traffic rule a", dlv(&edgepb.Delivery{
			TrafficRules: []*deliverypb.TrafficRule{
				{Name: "a", Expr: bad}}})},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.ErrorContains(t, checkExpressions(tt.give),
				tt.name+": orCondition[0].rules[0]: ")
		})
	}
}

// TestShippedSettings the rules the repo ships, in proxy.yaml and in the
// packages of recept, load.
func TestShippedSettings(t *testing.T) {
	const root = "../../../../"

	for _, file := range []string{
		"cmd/szedge/v1/proxy.yaml",
		"ui/apps/recept/pkg/api/ratelimit/limiters.yaml",
		"ui/apps/recept/pkg/owasp/crs-strict/ruleset.yaml",
	} {
		t.Run(filepath.Base(file), func(t *testing.T) {
			data, err := os.ReadFile(root + file)
			require.NoError(t, err)

			// the component of a package is a setting
			source := string(data)
			if _, c, ok := strings.Cut(source, "  component:\n"); ok {
				source = "setting:\n" + c
			}

			st, err := proxyconfig.Parse([]byte(source))
			require.NoError(t, err)
			normalize.NormalizeEdgeSetting(st)
			require.NoError(t, checkExpressions(st))

			s := &Space{Setting: st}
			require.NoError(t, s.buildSecurity(_empty))
			require.NoError(t, s.buildDelivery(_empty))
		})
	}
}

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

package szrule

import (
	"net/netip"
	"testing"

	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
)

const (
	_prefix = secpb.Operator_OPERATOR_PREFIX
	_in     = secpb.Operator_OPERATOR_IN
)

func TestMatchesAll(t *testing.T) {
	root := strRule(_path, "", _prefix, str("/"))
	login := strRule(_path, "", _prefix, str("/login"))

	tests := []struct {
		name string
		give *secpb.Expression
		want bool
	}{
		{name: "root prefix", give: ofRules(root), want: true},
		{name: "empty group", give: ofRules(), want: true},
		{name: "no group", give: &secpb.Expression{}, want: true},
		{name: "one group of all", want: true, give: &secpb.Expression{
			OrCondition: orOf(login, root),
		}},
		{name: "path", give: ofRules(login)},
		{name: "root and path", give: ofRules(root, login)},
		{name: "nested", give: &secpb.Expression{
			OrCondition: []*secpb.AndCondition{and(orOf(login), root)},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, MatchesAll(tt.give))
		})
	}
}

//nolint:funlen
func TestIPPrefixes(t *testing.T) {
	ipEq := func(v string) *secpb.Rule { return strRule(_ip, "", _eq, str(v)) }
	path := strRule(_path, "", _prefix, str("/"))

	tests := []struct {
		name string
		give *secpb.Expression
		want []string
	}{
		{name: "address", give: ofRules(ipEq("192.0.2.1")),
			want: []string{"192.0.2.1/32"}},
		{name: "cidr masked", give: ofRules(ipEq("10.1.2.3/8")),
			want: []string{"10.0.0.0/8"}},
		{name: "ipv6", give: ofRules(ipEq("2001:db8::/32")),
			want: []string{"2001:db8::/32"}},
		{name: "mapped", give: ofRules(ipEq("::ffff:10.0.0.0/104")),
			want: []string{"10.0.0.0/8"}},
		{name: "in list", give: ofRules(strRule(_ip, "", _in,
			strs("192.0.2.1", "198.51.100.0/24"))),
			want: []string{"192.0.2.1/32", "198.51.100.0/24"}},
		{name: "groups", give: &secpb.Expression{
			OrCondition: orOf(ipEq("192.0.2.1"), ipEq("198.51.100.0/24")),
		}, want: []string{"192.0.2.1/32", "198.51.100.0/24"}},
		{name: "ne", give: ofRules(strRule(_ip, "",
			secpb.Operator_OPERATOR_NE, str("192.0.2.1")))},
		{name: "ip and path", give: ofRules(ipEq("192.0.2.1"), path)},
		{name: "one group not ip", give: &secpb.Expression{
			OrCondition: orOf(ipEq("192.0.2.1"), path),
		}},
		{name: "bad value", give: ofRules(strRule(_ip, "", _in,
			strs("192.0.2.1", "x")))},
		{name: "short mapped", give: ofRules(ipEq("::ffff:0:0/80"))},
		{name: "empty list", give: ofRules(strRule(_ip, "", _in, strs()))},
		{name: "no group", give: &secpb.Expression{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := IPPrefixes(tt.give)

			assert.Equal(t, prefixesOf(tt.want), got)
		})
	}
}

//nolint:funlen
func TestMatchesClassical(t *testing.T) {
	classical := strRule(_srcPqc, "", _eq, str("false"))
	path := strRule(_path, "", _prefix, str("/"))

	tests := []struct {
		name string
		give *secpb.Expression
		want bool
	}{
		{name: "eq false", give: ofRules(classical), want: true},
		{name: "ne true", want: true,
			give: ofRules(strRule(_srcPqc, "", _opNe, str("true")))},
		{name: "one group suffices", want: true, give: &secpb.Expression{
			OrCondition: orOf(path, classical),
		}},
		{name: "eq true",
			give: ofRules(strRule(_srcPqc, "", _eq, str("true")))},
		{name: "ne false",
			give: ofRules(strRule(_srcPqc, "", _opNe, str("false")))},
		{name: "in",
			give: ofRules(strRule(_srcPqc, "", _in, strs("false")))},
		{name: "ne no value",
			give: ofRules(strRule(_srcPqc, "", _opNe, nil))},
		{name: "other source",
			give: ofRules(strRule(_srcTls, "", _eq, str("false")))},
		{name: "one more rule", give: ofRules(classical, path)},
		{name: "nested or", give: &secpb.Expression{
			OrCondition: []*secpb.AndCondition{and(orOf(path), classical)},
		}},
		{name: "nested and", give: &secpb.Expression{
			OrCondition: []*secpb.AndCondition{{
				Rules:        []*secpb.Rule{classical},
				AndCondition: orOf(path),
			}},
		}},
		{name: "empty group", give: ofRules()},
		{name: "no group", give: &secpb.Expression{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, MatchesClassical(tt.give))
		})
	}
}

func prefixesOf(list []string) []netip.Prefix {
	var prefixes []netip.Prefix
	for _, s := range list {
		prefixes = append(prefixes, netip.MustParsePrefix(s))
	}

	return prefixes
}

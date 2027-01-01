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

package szrule

import (
	"bytes"
	"net/netip"
	"strconv"
	"strings"

	"github.com/sentinez/contrib/pkg/bytesconv"
	chttp "github.com/sentinez/core/szhttp"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"google.golang.org/protobuf/types/known/structpb"
)

const (
	_bypass    = false
	_matched   = true
	_unmatched = false
)

func matchString(op secpb.Operator, src, des string) bool {
	switch op {
	case secpb.Operator_OPERATOR_EQ:
		return src == des
	case secpb.Operator_OPERATOR_NE:
		return src != des
	case secpb.Operator_OPERATOR_CONTAINS:
		return strings.Contains(src, des)
	case secpb.Operator_OPERATOR_PREFIX:
		return strings.HasPrefix(src, des)
	case secpb.Operator_OPERATOR_SUFFIX:
		return strings.HasSuffix(src, des)
	case secpb.Operator_OPERATOR_MATCHES:
		return matchRegex(des, bytesconv.S2b(src))
	case secpb.Operator_OPERATOR_GT, secpb.Operator_OPERATOR_GTE,
		secpb.Operator_OPERATOR_LT, secpb.Operator_OPERATOR_LTE:
		return matchNumber(op, src, des)
	default:
		return _unmatched
	}
}

func matchBytes(op secpb.Operator, src []byte, des string) bool {
	switch op {
	case secpb.Operator_OPERATOR_EQ:
		return bytesconv.B2s(src) == des
	case secpb.Operator_OPERATOR_NE:
		return bytesconv.B2s(src) != des
	case secpb.Operator_OPERATOR_CONTAINS:
		return bytes.Contains(src, bytesconv.S2b(des))
	case secpb.Operator_OPERATOR_PREFIX:
		return bytes.HasPrefix(src, bytesconv.S2b(des))
	case secpb.Operator_OPERATOR_SUFFIX:
		return bytes.HasSuffix(src, bytesconv.S2b(des))
	case secpb.Operator_OPERATOR_MATCHES:
		return matchRegex(des, src)
	case secpb.Operator_OPERATOR_GT, secpb.Operator_OPERATOR_GTE,
		secpb.Operator_OPERATOR_LT, secpb.Operator_OPERATOR_LTE:
		return matchNumber(op, bytesconv.B2s(src), des)
	default:
		return _unmatched
	}
}

// matchNumber compares src to des as numbers for GT, GTE, LT and LTE. A
// side that is not a number never matches.
func matchNumber(op secpb.Operator, src, des string) bool {
	a, err := strconv.ParseFloat(src, 64)
	if err != nil {
		return _unmatched
	}

	b, err := strconv.ParseFloat(des, 64)
	if err != nil {
		return _unmatched
	}

	switch op {
	case secpb.Operator_OPERATOR_GT:
		return a > b
	case secpb.Operator_OPERATOR_GTE:
		return a >= b
	case secpb.Operator_OPERATOR_LT:
		return a < b
	case secpb.Operator_OPERATOR_LTE:
		return a <= b
	default:
		return _unmatched
	}
}

func matchSourcePath(ctx chttp.Request, cond *secpb.Condition) bool {
	des := cond.GetValue().GetStringValue()
	src := ctx.Path()

	return matchBytes(cond.GetOperator(), src, des)
}

func matchSourceBody(ctx chttp.Request, cond *secpb.Condition) bool {
	src := ctx.Body()
	des := cond.GetValue().GetStringValue()

	return matchBytes(cond.GetOperator(), src, des)
}

func matchSourceHeader(ctx chttp.Request, cond *secpb.Condition) bool {
	key := cond.GetKey()
	val := cond.GetValue()
	op := cond.GetOperator()

	// no key: the presence of the keys listed
	if key == "" {
		return matchPresence(op, val, ctx.HasHeader)
	}

	return matchValues(op, ctx.HeaderValues(bytesconv.S2b(key)), val)
}

// matchSourceHost compares the host the edge serves, however the client
// writes it; buildEval normalized the value of cond (HostValue).
func matchSourceHost(ctx chttp.Request, cond *secpb.Condition) bool {
	src := chttp.NormalizeHost(ctx.Host())
	des := cond.GetValue().GetStringValue()

	return matchBytes(cond.GetOperator(), src, des)
}

func matchSourceQuery(ctx chttp.Request, cond *secpb.Condition) bool {
	key := cond.GetKey()
	val := cond.GetValue()
	op := cond.GetOperator()

	// no key: the presence of the keys listed
	if key == "" {
		return matchPresence(op, val, ctx.HasQuery)
	}

	return matchValues(op, ctx.QueryValues(bytesconv.S2b(key)), val)
}

// _noValue the values of an absent header or query parameter: it compares
// as an empty one.
var _noValue = [][]byte{nil}

// matchValues matches the values a request has for one header or query
// parameter: the upstream may read any of them. An operator matches when
// one of the values does; NE and NOT_IN, the negations of EQ and IN, when
// none of them is equal.
func matchValues(op secpb.Operator, srcs [][]byte,
	val *structpb.Value) bool {
	if len(srcs) == 0 {
		srcs = _noValue
	}

	if list := val.GetListValue(); list != nil {
		return matchOperator(op, anyListed(srcs, list.GetValues()))
	}

	des := val.GetStringValue()
	if op == secpb.Operator_OPERATOR_NE {
		return !anyMatches(secpb.Operator_OPERATOR_EQ, srcs, des)
	}

	return anyMatches(op, srcs, des)
}

func anyMatches(op secpb.Operator, srcs [][]byte, des string) bool {
	for _, src := range srcs {
		if matchBytes(op, src, des) {
			return _matched
		}
	}

	return _unmatched
}

// anyListed whether one of srcs equals one of list.
func anyListed(srcs [][]byte, list []*structpb.Value) bool {
	for _, v := range list {
		if anyMatches(secpb.Operator_OPERATOR_EQ, srcs, v.GetStringValue()) {
			return true
		}
	}

	return false
}

// matchPresence matches the presence of the key val names, or of the keys
// it lists: eq and in, all of them; ne and not in, none, so a request
// without any matches. It agrees with the script rulescript writes of the
// condition (ctx:has_header, not ctx:has_header...). has looks each key
// up, the request building no map of its keys.
func matchPresence(op secpb.Operator, val *structpb.Value,
	has func(k []byte) bool) bool {
	list := val.GetListValue()
	if list == nil {
		s := val.GetStringValue()
		if s == "" {
			return _unmatched
		}

		return matchOperator(op, has(bytesconv.S2b(s)))
	}

	var want bool
	switch op {
	case secpb.Operator_OPERATOR_EQ, secpb.Operator_OPERATOR_IN:
		want = true
	case secpb.Operator_OPERATOR_NE, secpb.Operator_OPERATOR_NOT_IN:
		want = false
	default:
		return _unmatched
	}

	for _, v := range list.GetValues() {
		s, ok := v.GetKind().(*structpb.Value_StringValue)
		if ok && has(bytesconv.S2b(s.StringValue)) != want {
			return _unmatched
		}
	}

	return _matched
}

func matchOperator(op secpb.Operator, ok bool) bool {
	switch op {
	case secpb.Operator_OPERATOR_IN:
		return ok
	case secpb.Operator_OPERATOR_NOT_IN:
		return !ok
	case secpb.Operator_OPERATOR_EQ:
		return ok
	case secpb.Operator_OPERATOR_NE:
		return !ok
	default:
		return ok
	}
}

// clientIP the address src names, an IPv4-mapped one as IPv4 and without
// zone. The zero one, which no prefix contains, when it names none.
func clientIP(src []byte) netip.Addr {
	p, err := chttp.ParsePrefix(bytesconv.B2s(src))
	if err != nil {
		return netip.Addr{}
	}

	return p.Addr()
}

// matchIP reports whether des, an address or a CIDR however it is written,
// is or contains client (clientIP). It agrees with IPPrefixes.
func matchIP(client netip.Addr, des string) bool {
	prefix, err := chttp.ParsePrefix(des)

	return err == nil && prefix.Contains(client)
}

func matchSourceIP(ctx chttp.Request, cond *secpb.Condition) bool {
	src := clientIP(ctx.RequestIP())

	switch cond.GetOperator() {
	case secpb.Operator_OPERATOR_EQ:
		des := cond.GetValue().GetStringValue()
		return matchIP(src, des)
	case secpb.Operator_OPERATOR_NE:
		des := cond.GetValue().GetStringValue()
		return !matchIP(src, des)
	case secpb.Operator_OPERATOR_IN:
		list := cond.GetValue().GetListValue()
		if list != nil {
			for _, v := range list.GetValues() {
				if matchIP(src, v.GetStringValue()) {
					return _matched
				}
			}
		}
		return _unmatched
	case secpb.Operator_OPERATOR_NOT_IN:
		list := cond.GetValue().GetListValue()
		if list != nil {
			for _, v := range list.GetValues() {
				if matchIP(src, v.GetStringValue()) {
					return _unmatched
				}
			}
		}
		return _matched
	default:
		return _unmatched
	}
}

func matchSourceMethod(ctx chttp.Request, cond *secpb.Condition) bool {
	src := ctx.Method()

	switch cond.GetOperator() {
	case secpb.Operator_OPERATOR_IN:
		list := cond.GetValue().GetListValue()
		if list != nil {
			for _, v := range list.GetValues() {
				if bytes.Equal(src, bytesconv.S2b(v.GetStringValue())) {
					return _matched
				}
			}
		}
		return _unmatched
	case secpb.Operator_OPERATOR_NOT_IN:
		list := cond.GetValue().GetListValue()
		if list != nil {
			for _, v := range list.GetValues() {
				if bytes.Equal(src, bytesconv.S2b(v.GetStringValue())) {
					return _unmatched
				}
			}
		}
		return _matched
	default:
		des := cond.GetValue().GetStringValue()
		return matchBytes(cond.GetOperator(), src, des)
	}
}

func matchSourceTLS(ctx chttp.Request, cond *secpb.Condition) bool {
	return matchBool(ctx.TLS(), cond)
}

// matchSourceTLSPQC whether the key exchange of the connection is
// post-quantum: false without TLS.
func matchSourceTLSPQC(ctx chttp.Request, cond *secpb.Condition) bool {
	return matchBool(chttp.IsPostQuantum(ctx.TLSGroup()), cond)
}

// matchBool compares the value of a boolean source to "true" or "false".
func matchBool(value bool, cond *secpb.Condition) bool {
	des := cond.GetValue().GetStringValue()
	src := strconv.FormatBool(value)

	switch cond.GetOperator() {
	case secpb.Operator_OPERATOR_EQ:
		return src == des
	case secpb.Operator_OPERATOR_NE:
		return src != des
	default:
		return _unmatched
	}
}

func matchSourceJA4(ctx chttp.Request, cond *secpb.Condition) bool {
	src := ctx.JA4()
	if src == "" {
		return _unmatched
	}
	des := cond.GetValue().GetStringValue()
	return matchString(cond.GetOperator(), src, des)
}

// matchSourceTLSGroup compares the IANA name of the key exchange group of
// the connection. Without TLS nothing matches, NE and NOT_IN included, as
// a request without JA4.
func matchSourceTLSGroup(ctx chttp.Request, cond *secpb.Condition) bool {
	src := chttp.TLSGroupName(ctx.TLSGroup())
	if src == "" {
		return _unmatched
	}

	val := cond.GetValue()

	switch op := cond.GetOperator(); op {
	case secpb.Operator_OPERATOR_EQ, secpb.Operator_OPERATOR_NE:
		return matchString(op, src, val.GetStringValue())
	case secpb.Operator_OPERATOR_IN, secpb.Operator_OPERATOR_NOT_IN:
		listed := anyListed([][]byte{bytesconv.S2b(src)},
			val.GetListValue().GetValues())

		return matchOperator(op, listed)
	default:
		return _unmatched
	}
}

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

package eventfilter

import (
	"fmt"
	"net/netip"
	"slices"

	"github.com/sentinez/common/szstorage/dbx"
)

// Op how a Match compares the value of its field to its own.
type Op string

// The operators of a Match, as a filter names them ("field|op:value").
const (
	// OpEq the field is the value; the one of a filter without operator, or
	// of "eq".
	OpEq Op = ""
	// OpNe the field, or none of the elements of an array one, is the value.
	OpNe Op = "ne"
	// OpContains the text holds the value, whatever the case.
	OpContains Op = "contains"
	// OpPrefix the text starts with the value, whatever the case.
	OpPrefix Op = "prefix"
	// OpGte the number is the value or more.
	OpGte Op = "gte"
	// OpLte the number is the value or less.
	OpLte Op = "lte"
	// OpCIDR the text is an IP of the value: a CIDR, or one IP.
	OpCIDR Op = "cidr"
)

// _named the operators a filter names.
var _named = []Op{OpNe, OpContains, OpPrefix, OpGte, OpLte, OpCIDR}

// parseOp the operator named name.
func parseOp(name string) (Op, bool) {
	if name == "eq" {
		return OpEq, true
	}

	op := Op(name)

	return op, slices.Contains(_named, op)
}

// appliesTo reports whether op compares a field of type typ.
func (op Op) appliesTo(typ dbx.ColumnType) bool {
	switch op {
	case OpContains, OpPrefix, OpCIDR:
		return typ == dbx.Text || typ == ""
	case OpGte, OpLte:
		return typ == dbx.Int4 || typ == dbx.Int8
	default:
		return true
	}
}

// networkOf the CIDR of value, a CIDR or an IP, its host bits cleared.
func networkOf(value string) (string, error) {
	if addr, err := netip.ParseAddr(value); err == nil && addr.Zone() == "" {
		return netip.PrefixFrom(addr, addr.BitLen()).String(), nil
	}

	prefix, err := netip.ParsePrefix(value)
	if err != nil {
		return "", fmt.Errorf("%w %q: want an IP or a CIDR",
			ErrInvalidValue, value)
	}

	return prefix.Masked().String(), nil
}

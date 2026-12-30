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
	"errors"
	"fmt"
	"strconv"

	"github.com/sentinez/common/szstorage/dbx"
)

// ErrUnknownField the error of a field the table of a Columns does not
// have among its Fields.
var ErrUnknownField = errors.New("unknown field")

// ErrInvalidValue the error of the value of a Match that is not one of
// the type of its field, e.g. a status that is not a number.
var ErrInvalidValue = errors.New("invalid value")

// Field is a field of the events a Match filters.
type Field struct {
	// Name of the field, its proto field name.
	Name string
	// Type of its value, dbx.Text when empty. dbx.IntArr and dbx.TextArr
	// are arrays of the integers and texts a Match compares.
	Type dbx.ColumnType
}

// IsArray reports whether the field holds several values.
func (f Field) IsArray() bool {
	return f.Type == dbx.TextArr || f.Type == dbx.IntArr
}

// Match the events whose field Field (an element of an array one) compares
// to Value by Op, in the type of the field.
type Match struct {
	Field string
	Op    Op
	Value string
}

// ValueOf the value of m as field holds it, the network of an OpCIDR; an
// ErrInvalidValue when it is not one, an ErrInvalidFilter when the operator
// of m does not compare the type of field.
func (m Match) ValueOf(field Field) (any, error) {
	if !m.Op.appliesTo(field.Type) {
		return nil, fmt.Errorf("%w: no %q of field %s",
			ErrInvalidFilter, m.Op, field.Name)
	}
	if m.Op == OpCIDR {
		return networkOf(m.Value)
	}

	return m.typed(field)
}

// typed the value of m in the type of field.
func (m Match) typed(field Field) (any, error) {
	var (
		value any
		err   error
	)

	switch field.Type {
	case dbx.Int4, dbx.IntArr:
		var n int64
		n, err = strconv.ParseInt(m.Value, 10, 32)
		value = int32(n) //nolint:gosec // parsed as 32 bits
	case dbx.Int8:
		value, err = strconv.ParseInt(m.Value, 10, 64)
	case dbx.Bool:
		value, err = strconv.ParseBool(m.Value)
	default:
		return m.Value, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w %q of field %s: want %s",
			ErrInvalidValue, m.Value, field.Name, field.Type)
	}

	return value, nil
}

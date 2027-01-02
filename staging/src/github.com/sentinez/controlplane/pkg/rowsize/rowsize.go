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

// Package rowsize bounds the rows centraldata syncs to the edges. Each is one
// gRPC message of a stream that carries the rows of every tenant: one larger
// than the edge takes would end it for all of them.
package rowsize

import (
	"github.com/sentinez/common/szerror"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
)

const (
	// MaxWritten the most bytes a row takes, encoded, to be stored by the
	// control plane.
	MaxWritten = 1 << 20
	// MaxParams the most bytes the params of an action take, encoded. They
	// are free, and a number of one digit takes eleven bytes.
	MaxParams = 16 << 10
	// MaxSynced the most bytes of a row centraldata sends. It is over
	// MaxWritten for what is added to a row as it is stored: its owner, the
	// seal of a private key.
	MaxSynced = 4 << 20
	// MaxMessage the most bytes of a message the client of centraldata
	// takes: a row of MaxSynced and what wraps it.
	MaxMessage = 2 * MaxSynced
)

// Check refuses, with InvalidArgument, a row too large to be stored.
func Check(row proto.Message) error {
	if size := sizeOf(row); size > MaxWritten {
		return szerror.StatusInvalidArgumentF(
			"too large: %d bytes, %d at most", size, MaxWritten)
	}

	return nil
}

// CheckRule is Check for a rule, and refuses params, those of its action,
// over MaxParams.
func CheckRule(rule proto.Message, params *structpb.Struct) error {
	if size := sizeOf(params); size > MaxParams {
		return szerror.StatusInvalidArgumentF(
			"action_params: too large: %d bytes, %d at most", size,
			MaxParams)
	}

	return Check(rule)
}

// sizeOf the size of m, measured on a copy: proto.Size writes what it finds
// in the message, and m is the caller's, which still stores and compares it.
func sizeOf(m proto.Message) int {
	return proto.Size(proto.Clone(m))
}

// Synced reports whether centraldata may send row.
func Synced(row proto.Message) bool {
	return proto.Size(row) <= MaxSynced
}

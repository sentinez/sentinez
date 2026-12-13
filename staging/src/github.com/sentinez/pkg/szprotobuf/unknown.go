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

package szprotobuf

import (
	"strconv"
	"strings"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protopath"
	"google.golang.org/protobuf/reflect/protorange"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Unknown returns what m holds that its descriptors do not know, as a
// message of a newer schema decoded by this binary: the fields it does
// not know, kept as unknown fields by the binary decoding, and the
// values of its enums it does not know, kept as numbers. Each is a path
// from m, e.g. "security.secrules[0].ingress.expr: field 4" or
// "rules[1].operator: enum value 12"; nil when m is fully known. The
// paths are built only for what it finds.
func Unknown(m proto.Message) []string {
	if m == nil {
		return nil
	}

	var paths []string
	// in the order of the field numbers, the unknown fields last: the
	// logs of a message are the same each time
	visit := func(p protopath.Values) error {
		last := p.Index(-1)
		switch {
		case last.Step.Kind() == protopath.UnknownAccessStep:
			for _, num := range unknownFields(last.Value.Bytes()) {
				paths = append(paths, pathOf(p.Path[:p.Len()-1],
					"field "+strconv.Itoa(int(num))))
			}
		case unknownEnum(p):
			paths = append(paths, pathOf(p.Path, "enum value "+
				strconv.Itoa(int(last.Value.Enum()))))
		}

		return nil
	}
	_ = protorange.Options{Stable: true}.Range(m.ProtoReflect(), visit, nil)

	return paths
}

// unknownEnum reports whether the last value of p is an enum value its
// descriptor does not know.
func unknownEnum(p protopath.Values) bool {
	fd := enumField(p)
	if fd == nil {
		return false
	}

	return fd.Enum().Values().ByNumber(p.Index(-1).Value.Enum()) == nil
}

// enumField the field of the last value of p, a single value of it, an
// element or a map value; nil when it is not an enum.
func enumField(p protopath.Values) protoreflect.FieldDescriptor {
	var fd protoreflect.FieldDescriptor
	switch p.Index(-1).Step.Kind() {
	case protopath.FieldAccessStep:
		if fd = p.Index(-1).Step.FieldDescriptor(); fd.IsList() ||
			fd.IsMap() {
			return nil
		}
	case protopath.ListIndexStep:
		fd = p.Index(-2).Step.FieldDescriptor()
	case protopath.MapIndexStep:
		fd = p.Index(-2).Step.FieldDescriptor().MapValue()
	default:
		return nil
	}

	if fd.Enum() == nil {
		return nil
	}

	return fd
}

// pathOf what, found at path, as a path from its root message, which
// path starts with: e.g. "a.b[0]: what", or what alone at the root.
func pathOf(path protopath.Path, what string) string {
	from := strings.TrimPrefix(path[1:].String(), ".")
	if from == "" {
		return what
	}

	return from + ": " + what
}

// unknownFields the numbers of the fields of raw, the unknown fields of
// a message, each once; the ones parsed before raw turns invalid.
func unknownFields(raw []byte) []protowire.Number {
	var nums []protowire.Number
	for len(raw) > 0 {
		num, _, n := protowire.ConsumeField(raw)
		if n < 0 {
			break
		}

		if len(nums) == 0 || nums[len(nums)-1] != num {
			nums = append(nums, num)
		}
		raw = raw[n:]
	}

	return nums
}

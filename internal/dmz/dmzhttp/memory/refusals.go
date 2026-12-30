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

package memory

import (
	"strings"

	"github.com/sentinez/common/szcodec/protobuf"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szsync"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
)

// applyFunc the change hook of a synced map of settings.
type applyFunc func(id string, prev, next *edgepb.Setting)

// refusals the settings of a synced map this edge refuses: those holding
// what it does not understand (protobuf.Unknown), written by a newer
// edge or control plane. Serving one would drop what it does not
// understand, e.g. a condition narrowing a BLOCK rule, which then blocks
// more: the setting in force stays until one this edge understands
// replaces it.
type refusals struct {
	// source names the map in the logs
	source string
	// inForce the setting in force of each refused resource, by id: nil
	// for a resource none was in force for
	inForce *szsync.Map[string, *edgepb.Setting]
}

func newRefusals(source string) *refusals {
	return &refusals{
		source:  source,
		inForce: szsync.NewMap[string, *edgepb.Setting](),
	}
}

// gate wraps apply: it refuses the settings this edge does not
// understand, and applies the next one it understands over the setting
// in force, not over the refused one the map held.
func (r *refusals) gate(apply applyFunc) applyFunc {
	return func(id string, prev, next *edgepb.Setting) {
		if r.refuse(id, prev, next) {
			return
		}

		if held, ok := r.inForce.Load(id); ok {
			r.inForce.Delete(id)
			prev = held
		}

		apply(id, prev, next)
	}
}

// ownedId the id in the synced map of the setting owner holds a namespace
// with.
func ownedId(owner string) string {
	return strings.TrimPrefix(owner, _ctlOwner)
}

// current the setting of resource id in force, given s, the one the map
// holds: s, or the one in force when s was refused, nil for none.
func (r *refusals) current(id string, s *edgepb.Setting) *edgepb.Setting {
	if held, ok := r.inForce.Load(id); ok {
		return held
	}

	return s
}

// refuse reports whether next holds what this edge does not understand,
// keeping prev as the setting in force of id at the first refusal.
func (r *refusals) refuse(id string, prev, next *edgepb.Setting) bool {
	unknown := protobuf.Unknown(next)
	if len(unknown) == 0 {
		return false
	}

	r.inForce.LoadOrStore(id, prev)

	logRefused(r.source, "setting of resource "+id+" ("+namespace(next)+
		")", unknown)

	return true
}

// logRefused logs that what, of source, is refused for holding unknown,
// the paths of protobuf.Unknown.
func logRefused(source, what string, unknown []string) {
	szlog.Errorf("edge: %s: %s refused, the setting in force stays: "+
		"written by a newer version, it holds what this edge does not "+
		"understand, upgrade it: %s", source, what,
		strings.Join(unknown, ", "))
}

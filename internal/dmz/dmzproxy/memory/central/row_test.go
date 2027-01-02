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

package central

import (
	"testing"

	"github.com/sentinez/common/szstorage/dbx"
	sztable "github.com/sentinez/common/szstorage/table"
	centraldatapb "github.com/sentinez/sentinez/api/proto/sentinez/apps/centraldata/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	securitypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/sources"
	"github.com/sentinez/sentinez/pkg/cluster"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/types/known/anypb"
)

// TestNewRow every table a setting is built from has its row type.
func TestNewRow(t *testing.T) {
	assert.IsType(t, &platformpb.Resource{},
		newRow(sztable.PlatformResources))
	assert.Nil(t, newRow(dbx.Table("platform.future")))
}

// TestUnknownOfTheResource a row tells what it holds that this edge does not
// understand: the setting of its resource is not rebuilt, those of the others
// are.
func TestUnknownOfTheResource(t *testing.T) {
	sink := NewSink(t.Context(), sources.New(&cluster.Cluster{}, nil))
	packed, err := anypb.New(&securitypb.SecRule{
		Id: "srule_1", Owner: &typepb.Owner{ResourceId: "rsrc_1"},
	})
	require.NoError(t, err)
	// the field 90 of a newer version
	packed.Value = protowire.AppendVarint(protowire.AppendTag(packed.Value,
		90, protowire.VarintType), 1)

	require.NoError(t, sink.Apply(&centraldatapb.Change{
		Table: sztable.SecuritySecRules.String(),
		Op:    centraldatapb.Change_OP_UPSERT, Id: "srule_1", Row: packed,
	}))

	assert.Equal(t, []string{"security.secrules srule_1 field 90"},
		sink.unknownOf("rsrc_1"))
	assert.Empty(t, sink.unknownOf("rsrc_2"))
}

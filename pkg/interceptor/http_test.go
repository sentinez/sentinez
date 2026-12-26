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

package interceptor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/core/szgrpc/grpcgateway"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	securitypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const _httpRuleId = "rule_1"

// ruleServer is a security service whose rules are all of tnt_a.
type ruleServer struct {
	securitypb.UnimplementedSecurityServiceServer
	az *authz.Authorizer
}

func (s ruleServer) DeleteSecRule(ctx context.Context,
	_ *securitypb.DeleteSecRuleRequest,
) (*securitypb.DeleteSecRuleResponse, error) {
	return &securitypb.DeleteSecRuleResponse{},
		s.az.RequireTenant(ctx, "tnt_a")
}

// deleteRule sends DELETE /security/secrule/{id} through the gateway to a
// ruleServer, as a user of members, and returns the HTTP status.
func deleteRule(t *testing.T, token string, members *memberships) int {
	t.Helper()

	az := authz.New(members, nil)
	conn := grpcgateway.NewLocalConn(LocalOptions(az)...)
	t.Cleanup(func() { _ = conn.Close() })
	securitypb.RegisterSecurityServiceServer(conn, ruleServer{az: az})

	mux := runtime.NewServeMux()
	require.NoError(t, securitypb.RegisterSecurityServiceHandlerClient(
		t.Context(), mux, securitypb.NewSecurityServiceClient(conn)))

	req := httptest.NewRequest(http.MethodDelete,
		"/security/secrule/"+_httpRuleId, nil)
	if token != "" {
		req.Header.Set("Authorization", token)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	return rec.Code
}

func TestHTTPStatus(t *testing.T) {
	const (
		read  = typepb.Permission_PERMISSION_READ
		write = typepb.Permission_PERMISSION_WRITE
	)
	token := tokenOf(t, _portal)
	tests := []struct {
		name      string
		giveToken string
		give      []*platformpb.Member
		want      int
	}{
		{"no token", "", nil, http.StatusUnauthorized},
		{"associate", token, []*platformpb.Member{
			in("tnt_a", typepb.Role_ROLE_ASSOCIATE)}, http.StatusForbidden},
		{"member", token, []*platformpb.Member{
			in("tnt_a", typepb.Role_ROLE_MEMBER)}, http.StatusOK},
		{"member of another tenant only", token, []*platformpb.Member{
			in("tnt_a", typepb.Role_ROLE_ASSOCIATE),
			in("tnt_b", typepb.Role_ROLE_ADMIN)}, http.StatusForbidden},
		{"partner that reads", token,
			[]*platformpb.Member{partner(read)}, http.StatusForbidden},
		{"partner that writes", token,
			[]*platformpb.Member{partner(read, write)}, http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := deleteRule(t, tt.giveToken, &memberships{members: tt.give})

			assert.Equal(t, tt.want, got)
		})
	}
}

// TestHTTPStatus_SwitchedOff: what is switched off is refused at the next
// call.
func TestHTTPStatus_SwitchedOff(t *testing.T) {
	token := tokenOf(t, _portal)
	members := &memberships{members: []*platformpb.Member{
		partner(typepb.Permission_PERMISSION_WRITE)}}
	require.Equal(t, http.StatusOK, deleteRule(t, token, members))

	members.members = []*platformpb.Member{partner()}
	assert.Equal(t, http.StatusForbidden, deleteRule(t, token, members))
}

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
	"strings"
	"sync"

	"github.com/sentinez/common/szerror"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/headers"
	"github.com/sentinez/core/szgrpc/grpcgateway"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

// Authorize returns a server interceptor that denies a call by default:
//   - a method marked public is open, and sees the caller when it sent a
//     valid token;
//   - any other method, including one without an x_method option, needs a
//     valid token of a site the method allows;
//   - a user of the portal also needs a membership, read from roles, that
//     x_method grants the method. Its tenant is checked by the service,
//     which alone knows the one of the call (see authz.Authorizer).
//
// The caller is then available from [headers.GetAuth]. roles may be nil on
// a server without a method that needs a role: such a method is denied.
func Authorize(roles RoleChecker) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler) (any, error) {

		ctx, err := authorizeCall(ctx, info.FullMethod, roles)
		if err != nil {
			return nil, err
		}

		return handler(ctx, req)
	}
}

// RoleChecker tells whether the caller may call a method through one of its
// memberships, and returns the context of the call; *authz.Authorizer is
// one.
type RoleChecker interface {
	RequireAny(ctx context.Context,
		method *typepb.XMethod) (context.Context, error)
}

func authorizeCall(ctx context.Context, fullMethod string,
	roles RoleChecker) (context.Context, error) {

	method := MethodOf(fullMethod)

	auth, err := headers.GetAuth(ctx)
	setCaller(ctx, auth)
	if method.GetPublic() {
		if err == nil {
			ctx = headers.WithAuth(ctx, auth)
		}

		return ctx, nil
	}

	if err != nil {
		return ctx, err
	}

	if err = auth.Check(method); err != nil {
		return ctx, err
	}

	ctx = headers.WithAuth(ctx, auth)
	if err = bindCertificate(ctx); err != nil {
		return ctx, err
	}

	return authorizeRole(ctx, auth, method, roles)
}

// authorizeRole fails unless the caller has a role that opens method, for
// the callers that need one: neither the admin site nor a service
// does.
func authorizeRole(ctx context.Context, auth *headers.Auth,
	method *typepb.XMethod, roles RoleChecker) (context.Context, error) {

	if auth.IsAdmin() || auth.IsService() || method.GetNoRole() {
		return authz.WithMethod(ctx, method), nil
	}

	if roles == nil || len(method.GetRoles()) == 0 {
		return ctx, szerror.StatusForbiddenF(
			"access denied: no role allows the call")
	}

	return roles.RequireAny(ctx, method)
}

// _methods caches the x_method option of each method looked up by
// [MethodOf]: full method name to *typepb.XMethod, nil when it has none or
// is unknown (the registry is complete once the program is initialized).
var _methods sync.Map

// MethodOf returns the x_method option of the gRPC method fullMethod
// ("/pkg.Service/Method"), or nil when it has none or is unknown. The
// option of a method is looked up once.
func MethodOf(fullMethod string) *typepb.XMethod {
	if cached, ok := _methods.Load(fullMethod); ok {
		method, _ := cached.(*typepb.XMethod)
		return method
	}

	method := lookupMethod(fullMethod)
	_methods.Store(fullMethod, method)

	return method
}

func lookupMethod(fullMethod string) *typepb.XMethod {
	name := strings.ReplaceAll(strings.TrimPrefix(fullMethod, "/"), "/", ".")

	desc, err := protoregistry.GlobalFiles.
		FindDescriptorByName(protoreflect.FullName(name))
	if err != nil {
		return nil
	}

	md, ok := desc.(protoreflect.MethodDescriptor)
	if !ok {
		return nil
	}

	ext := proto.GetExtension(md.Options(), typepb.E_XMethod)
	method, _ := ext.(*typepb.XMethod)

	return method
}

// AuthorizeStream is [Authorize] for the streaming calls: the same rules,
// applied once when the stream opens, and the caller is on the context of
// the stream. The memberships are not kept there: the service reads them
// again while the stream lasts.
func AuthorizeStream(roles RoleChecker) grpc.StreamServerInterceptor {
	return func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo,
		handler grpc.StreamHandler) error {

		ctx, err := authorizeCall(ss.Context(), info.FullMethod, roles)
		if err != nil {
			return err
		}

		ctx = authz.WithMethod(ctx, MethodOf(info.FullMethod))

		return handler(srv, &authStream{ServerStream: ss, ctx: ctx})
	}
}

// authStream is a stream whose context carries the caller.
type authStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s *authStream) Context() context.Context { return s.ctx }

// ServerOptions returns the gRPC server options that install [Authorize] and
// [AuthorizeStream] on a server, the memberships read from roles.
func ServerOptions(roles RoleChecker) []grpc.ServerOption {
	return []grpc.ServerOption{
		grpc.ChainUnaryInterceptor(Authorize(roles)),
		grpc.ChainStreamInterceptor(AuthorizeStream(roles)),
	}
}

// ServiceOptions is ServerOptions for a server that reads no memberships:
// it refuses the methods that need a role, and takes those open to the
// services, the admin and the public.
func ServiceOptions() []grpc.ServerOption {
	return ServerOptions(nil)
}

// LocalOptions returns the options of a grpcgateway.LocalConn that install
// [Authorize] and [AuthorizeStream], the memberships read from roles.
func LocalOptions(roles RoleChecker) []grpcgateway.LocalOption {
	return []grpcgateway.LocalOption{
		grpcgateway.WithUnaryInterceptors(Authorize(roles)),
		grpcgateway.WithStreamInterceptors(AuthorizeStream(roles)),
	}
}

// bindCertificate fails when a service token travels on a connection whose
// verified client certificate is of another service: a token stolen from
// one service is of no use with the certificate of another. The check is
// skipped on a connection without a client certificate (plaintext).
func bindCertificate(ctx context.Context) error {
	auth, err := headers.GetAuth(ctx)
	if err != nil || !auth.IsService() {
		return nil
	}

	cn, ok := PeerCommonName(ctx)
	if !ok || cn == auth.GetName() {
		return nil
	}

	return szerror.StatusForbiddenF(
		"service token of %q on the certificate of %q", auth.GetName(), cn)
}

// PeerCommonName returns the common name of the verified client certificate
// of the call; false on a connection without one.
func PeerCommonName(ctx context.Context) (string, bool) {
	p, ok := peer.FromContext(ctx)
	if !ok {
		return "", false
	}

	info, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok || len(info.State.VerifiedChains) == 0 ||
		len(info.State.VerifiedChains[0]) == 0 {
		return "", false
	}

	return info.State.VerifiedChains[0][0].Subject.CommonName, true
}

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

package space

import (
	"errors"
	"fmt"
	"slices"

	"github.com/sentinez/common/szdef/normalize"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szsecurity/seal"
	"github.com/sentinez/defense/szcrypto/certs"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/blocklist"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/cdnrules"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/certificates"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/rooms"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/routes"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/scripts"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/secratelimits"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/secrules"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/secrulesets"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/tenant"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/trafficrules"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/upstream"
)

// Builder builds the spaces of an edge.
type Builder struct {
	// Upstream makes their reverse proxies
	Upstream upstream.Maker
	// Sealer opens the certificates of the settings; nil without
	// SZ_DATA_KEY: the edge then serves none of them
	Sealer *seal.Sealer
}

// Build the Space of st, a normalized setting of owner, for the namespace
// prev serves now, nil for none. It takes over from prev what a reload must
// not lose: the counters of the limiters and the clients they block, the
// queues of the waiting rooms, the warm Lua states and the connections to the
// upstreams. A prev of another tenant gives nothing.
//
// It changes nothing of prev, which keeps serving: the Space has to be
// started (Space.Start) to take its place, or released otherwise. The error
// joins the one of every part that fails.
func (b *Builder) Build(prev *Space, owner *tenant.Tenant,
	st *edgepb.Setting) (*Space, error) {
	if prev == nil || tenantOf(prev.Setting) != tenantOf(st) {
		prev = _empty
	}

	s := &Space{
		Setting:    st,
		Tenant:     owner,
		CacheScope: cacheScope(st),
		Routes:     routes.Build(st.GetIngress().GetResource()),
	}

	err := errors.Join(
		b.buildUpstreams(s, prev),
		b.buildCertificate(s),
		s.buildSecurity(prev),
		s.buildDelivery(prev),
	)
	if err != nil {
		s.Release(prev)
		return nil, err
	}

	return s, nil
}

// buildCertificate the certificate s serves for its custom domain: none
// without one or in passthrough mode, which serve none, and none, logged,
// when no server certificate of its setting is valid now. That takes time
// alone, and must not keep the changes of the namespace, its block rules
// included, off the edge.
func (b *Builder) buildCertificate(s *Space) error {
	domain := s.Resource().GetDomain()
	sealed := s.Setting.GetIngress().GetTls().GetCertificates()
	if len(sealed) == 0 || domain == "" || !s.Terminates() {
		return nil
	}

	cert, err := certificates.Open(b.Sealer, domain, sealed)
	if errors.Is(err, certs.ErrNoValidCertificate) {
		szlog.Errorf("edge: %q is loaded without the certificate of its "+
			"custom domain: %v", s.Resource().GetNamespace(), err)

		return nil
	}

	s.Cert = cert

	return err
}

// buildSecurity the scripts, the secrules, the limiters and the WAF of s, and
// what they block in the TLS handshake.
func (s *Space) buildSecurity(prev *Space) error {
	var errScript, errRule, errLimiter, errWAF error
	sec := s.Setting.GetSecurity()

	s.Scripts, errScript = scripts.Build(prev.Scripts,
		s.Setting.GetScripting().GetScripts())
	s.SecRules, errRule = secrules.Build(sec.GetSecrules())
	s.Ranges = blocklist.NewRanges(secrules.BlockedPrefixes(s.SecRules))
	s.Classical = secrules.BlocksClassical(s.SecRules)
	errLimiter = s.buildLimiters(prev, sec.GetLimiters())

	s.WAF, errWAF = secrulesets.Build(sec.GetRuleset())
	if errWAF != nil {
		errWAF = fmt.Errorf("rulesets: init coraza waf: %w", errWAF)
	}

	return errors.Join(errScript, errRule, errLimiter, errWAF)
}

// buildLimiters the limiters of s, and the clients they block in the TLS
// handshake: the ones of prev stay blocked as long as a limiter blocks
// there.
func (s *Space) buildLimiters(prev *Space, limits []*secpb.RateLimit,
) error {
	clients := prev.Clients
	if clients == nil {
		clients = blocklist.NewClients()
	}

	var err error
	s.Limiters, err = secratelimits.Build(prev.Limiters, limits,
		clients.Block)

	if slices.ContainsFunc(s.Limiters, func(e secratelimits.Entry) bool {
		return e.Transport
	}) {
		s.Clients = clients
	}

	return err
}

// buildDelivery the waiting rooms, the traffic rules and the CDN rules of s.
func (s *Space) buildDelivery(prev *Space) error {
	var errRoom, errTraffic, errCDN error
	d := s.Setting.GetDelivery()

	s.Rooms, errRoom = rooms.Build(prev.Rooms, d.GetWaitingRooms())
	s.TrafficRules, errTraffic = trafficrules.Build(d.GetTrafficRules())
	s.CDNRules, errCDN = cdnrules.Build(normalize.CDNRules(d))

	return errors.Join(errRoom, errTraffic, errCDN)
}

// buildUpstreams the proxies of the upstreams of s, dialed with its upstream
// TLS settings: when those fail so does s, its upstreams are never dialed
// without the CAs or the client certificate it asks for. In passthrough mode
// it has the addresses instead, for the listener.
func (b *Builder) buildUpstreams(s, prev *Space) error {
	res := s.Resource()
	if !s.Terminates() {
		s.Passthrough = upstream.PassthroughAddrs(res)
		return nil
	}

	conf, err := certificates.UpstreamTLS(b.Sealer, s.Setting)
	if err != nil {
		return fmt.Errorf("reverse proxy: upstream tls: %w", err)
	}

	s.Upstreams, err = b.Upstream.Build(prev.Upstreams, res,
		upstream.Dial{TLS: conf, Conns: s.Tenant.Conns()})

	return err
}

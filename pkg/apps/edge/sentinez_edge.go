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

// Package edge provides the implementation of the SentinezEdgeServiceServer
// interface.
package edge

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szlog/sdklog"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory"
	edgeyaml "github.com/sentinez/sentinez/pkg/apps/edge/yaml"
	"github.com/sentinez/sentinez/pkg/cluster/leader"
	"github.com/sentinez/sentinez/pkg/network"
)

//
// Package edge implements the core Edge Server component.
//
// The Edge Server acts as the main HTTP entrypoint of the system,
// handling incoming traffic and routing it through the configured
// proxy, WAF, and routing layers.
//
// This component integrates tightly with the `runner` package for
// controlled startup and graceful shutdown.
//

// NewSentinezEdgeServer initializes and returns a new Edge Server instance.
// The Edge Server is responsible for handling all external HTTP traffic
//
// Parameters:
//   - conf: The configuration of the edge.
//   - elector: Campaigns for the leadership of the zone (Lead).
//
// Returns:
//   - *SentinezEdgeServer: A new Edge Server instance ready to be started.
//   - error: error when create server
func NewSentinezEdgeServer(conf *settingpb.Config, elector *leader.Elector,
) (*SentinezEdgeServer, error) {

	localSetting, err := edgeyaml.LoadSetting(conf)
	if err != nil {
		return nil, err
	}

	mem, err := memory.New(conf)
	if err != nil {
		return nil, err
	}

	logExporter, err := sdklog.New(conf)
	if err != nil {
		return nil, err
	}

	flows, err := newFlowTracker(conf, mem.Setting().Load)
	if err != nil {
		return nil, err
	}

	return &SentinezEdgeServer{
		engine:      newEngine(conf),
		setting:     localSetting,
		memstore:    mem,
		conf:        conf,
		logExporter: logExporter,
		elector:     elector,
		synced:      make(chan struct{}),
		refused:     newRefusals(_blockedClients),
		classical:   newRefusals(_classicalClients),
		flows:       flows,
	}, nil
}

// SentinezEdgeServer represents the core edge server.
// It wraps an `stdhttp.Server` for network operations
// and holds the runtime proxy configuration.
//
// The SentinezEdgeServer is the main handler of the edge service —
// all ingress traffic is processed and dispatched here.
type SentinezEdgeServer struct {
	// engine the HTTP server of the flags and the maker of its reverse
	// proxies; never changed, Shutdown may run without Start or beside it
	engine      dmzproxy.Engine
	conf        *settingpb.Config
	setting     *edgepb.Setting
	memstore    *memory.Memory
	chain       *chains.Chain
	logExporter *sdklog.Exporter
	elector     *leader.Elector
	// synced is closed once the memstore synced with the cluster
	synced chan struct{}
	// refused counts the handshakes refused to blocked clients
	refused *refusals
	// classical counts those refused to clients without a post-quantum
	// key exchange
	classical *refusals
	// flows tells the dataplane whose the connections are, nil without one
	flows *flowTracker

	// leading counts the running Lead; leadClosed stops new ones
	leadMu     sync.Mutex
	leadClosed bool
	leading    sync.WaitGroup
}

// Shutdown gracefully stops the Edge Server: it lets the requests in
// flight finish, exports their logs, then leaves the cluster.
//
// This method is automatically invoked by the `runner` package
// during the service shutdown phase.
func (s *SentinezEdgeServer) Shutdown(ctx context.Context) error {
	szlog.Debugf("application is shutting down")
	s.endLead()

	// one statement each, in this order: the last requests use the chain,
	// the exporter and the stores until the server stopped
	err := s.stopServing(ctx)
	s.refused.close()
	s.classical.close()
	err = errors.Join(err, s.flows.close())

	// nil if never started
	if s.chain != nil {
		err = errors.Join(err, s.chain.Close())
	}

	err = errors.Join(err, s.logExporter.Shutdown(ctx))

	return errors.Join(err, s.memstore.Shutdown(ctx))
}

// stopServing stops the HTTP server within two thirds of the time ctx
// leaves: a request that does not end must not cost the logs of the others,
// flushed next.
func (s *SentinezEdgeServer) stopServing(ctx context.Context) error {
	if deadline, ok := ctx.Deadline(); ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx,
			time.Until(deadline)*2/3)
		defer cancel()
	}

	return s.engine.Server.Shutdown(ctx)
}

// Start serves the HTTP traffic of the edge, TCP and QUIC on SZ_ADDRESS,
// until the server stops. It is called by the runner lifecycle.
func (s *SentinezEdgeServer) Start() error {
	if err := s.initialize(); err != nil {
		return err
	}

	addr := s.conf.GetDefault(settingpb.Sz_SZ_ADDRESS, defaults.HTTPSAddress)

	// read before listening: a bad setting fails without binding addr
	proxies, err := s.trustedProxies()
	if err != nil {
		return err
	}

	tlsOpts, tlsConf, err := s.tlsOptions(proxies)
	if err != nil {
		return err
	}

	ln, err := listen(addr, tlsConf,
		network.WithPassthrough(s.memstore.Passthrough),
		network.WithOnPassthrough(s.passed),
		network.WithUpstreamGuard(s.memstore.UpstreamGuard()))
	if err != nil {
		return err
	}
	defer ln.close()

	opts := slices.Concat(tlsOpts, ln.options(),
		[]szhttp.ServerOption{szhttp.WithTrustedProxies(proxies)},
		s.engine.Options)

	return s.engine.Server.ListenAndServe(addr, opts...)
}

// trustedProxies the proxies of SZ_TRUSTED_PROXIES, whose forward
// headers name the client.
func (s *SentinezEdgeServer) trustedProxies() (szhttp.TrustedProxies, error) {
	key := settingpb.Sz_SZ_TRUSTED_PROXIES

	proxies, err := szhttp.ParseTrustedProxies(s.conf.Get(key))
	if err != nil {
		return proxies, fmt.Errorf("%s: %w", key, err)
	}

	return proxies, nil
}

// tlsOptions the TLS of the edge: the certificate of the flags, else the
// ones of the domains. The config is also the one QUIC listens with. The
// clients a namespace blocks (Memory.Blocked: its limiters, the IP ranges
// of its secrules) are refused and counted, unless their peer is one of
// proxies. So are the clients without a post-quantum key exchange, where
// a secrule blocks them (Memory.BlocksClassical), the proxies included.
func (s *SentinezEdgeServer) tlsOptions(proxies szhttp.TrustedProxies) (
	[]szhttp.ServerOption, *tls.Config, error) {
	certFile := s.conf.GetFlag().GetCertFile()
	keyFile := s.conf.GetFlag().GetCertKeyFile()

	conf, err := newTLSConfig(certFile, keyFile, tlsDomains{
		getCert:    s.memstore.Certificates().GetCertificate,
		terminates: s.memstore.Terminates,
		blocked:    blockedPeer(proxies, s.memstore.Blocked, s.refused.add),
		classical: classicalPeer(s.memstore.BlocksClassical,
			s.classical.add),
		accepted: s.flows.terminated,
	})
	if err != nil {
		return nil, nil, err
	}

	return []szhttp.ServerOption{
		szhttp.WithCertificate(certFile, keyFile),
		szhttp.WithTLSConfig(conf),
	}, conf, nil
}

// passed tells the dataplane conn, passed through to serverName.
func (s *SentinezEdgeServer) passed(serverName string,
	conn *network.StdConn) {
	if ns, ok := s.memstore.Namespace(serverName); ok {
		s.flows.passed(ns, conn)
	}
}

type listeners struct {
	std  *network.StdListener
	quic *network.QuicListener
}

// listen on addr: TCP with tcpOpts, which pass the TLS of the passthrough
// domains through untouched, and QUIC, which terminates it.
func listen(addr string, tlsConf *tls.Config,
	tcpOpts ...network.NetworkOption) (*listeners, error) {
	std, err := network.StdListen(addr,
		append(tcpOpts, network.WithTCP())...)
	if err != nil {
		return nil, err
	}

	quic, err := network.QuicListen(addr, network.WithTLSConfig(tlsConf))
	if err != nil {
		_ = std.Close()

		return nil, err
	}

	return &listeners{std: std, quic: quic}, nil
}

// options serve on the listeners.
func (l *listeners) options() []szhttp.ServerOption {
	return []szhttp.ServerOption{
		szhttp.WithStdListener(l.std),
		szhttp.WithQuicListener(l.quic),
	}
}

func (l *listeners) close() {
	_ = l.std.Close()
	_ = l.quic.Close()
}

// tlsDomains the domains the edge terminates the TLS of.
type tlsDomains struct {
	// getCert the certificate of a domain, nil when it has none
	getCert func(*tls.ClientHelloInfo) (*tls.Certificate, error)
	// terminates Memory.Terminates
	terminates func(serverName string) (string, bool)
	// blocked whether the client at remote is blocked in namespace ns;
	// nil blocks none
	blocked func(ns string, remote net.Addr) bool
	// classical whether namespace ns refuses a client supporting groups,
	// for want of a post-quantum one; nil refuses none
	classical func(ns string, groups []tls.CurveID) bool
	// accepted is told each connection terminated, of namespace ns; nil
	// for none
	accepted func(ns string, chi *tls.ClientHelloInfo)
}

// errBlocked the handshake of a client a limiter of the namespace blocks.
var errBlocked = errors.New("client blocked")

// blockedPeer reports whether blocked (Memory.Blocked) blocks the peer of
// a connection in a namespace, unless the peer is one of proxies: its
// address is not the one of the client then. Each peer it blocks is told
// to refused.
func blockedPeer(proxies szhttp.TrustedProxies,
	blocked func(ns string, addr netip.Addr) bool, refused func(ns string),
) func(string, net.Addr) bool {
	return func(ns string, remote net.Addr) bool {
		peer, ok := peerAddr(remote)
		addr := peer.Addr()
		// blocked first: nearly always false, it spares the proxies scan
		if !ok || !blocked(ns, addr) || proxies.TrustsAddr(addr) {
			return false
		}

		refused(ns)

		return true
	}
}

// classicalPeer reports whether a client supporting groups is refused in a
// namespace, as it has no hybrid and blocks (Memory.BlocksClassical) says
// the namespace blocks such clients. Each one refused is told to refused.
// The address of the client does not matter, not even a trusted proxy:
// the rule is on the connection, whoever makes it.
func classicalPeer(blocks func(ns string) bool, refused func(ns string),
) func(string, []tls.CurveID) bool {
	supported := szhttp.TLSHybrids()

	return func(ns string, groups []tls.CurveID) bool {
		// hybrid first: true of most clients, it spares the lookup
		if slices.ContainsFunc(groups, func(g tls.CurveID) bool {
			return slices.Contains(supported, g)
		}) || !blocks(ns) {
			return false
		}

		refused(ns)

		return true
	}
}

// peerAddr the address of remote, the peer of a TCP or QUIC connection.
func peerAddr(remote net.Addr) (netip.AddrPort, bool) {
	switch a := remote.(type) {
	case *net.TCPAddr:
		return a.AddrPort(), true
	case *net.UDPAddr:
		return a.AddrPort(), true
	default:
		return netip.AddrPort{}, false
	}
}

// newTLSConfig serves the certificate getCert gives for the domain the
// client names, else the one of the files. The files are loaded up front:
// the QUIC listener clones the config when it is created, so only getCert,
// called on each handshake, can serve certificates added later.
func newTLSConfig(certFile, keyFile string, d tlsDomains,
) (*tls.Config, error) {
	conf := &tls.Config{
		GetCertificate: d.getCert,
		MinVersion:     tls.VersionTLS13,
	}

	if certFile != "" && keyFile != "" {
		cert, err := tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			return nil, fmt.Errorf("load certificate: %w", err)
		}

		// every domain has a certificate then, the one of the files
		conf.Certificates = []tls.Certificate{cert}
	}

	conf.GetConfigForClient = configForClient(conf, d)

	return conf, nil
}

// configForClient fails the handshake of a name the edge does not
// terminate with unrecognized_name, the one of a client the namespace
// blocks (errBlocked), and the one of a client it refuses for want of a
// post-quantum key exchange with handshake_failure. It remembers the
// fingerprint and the namespace of the others for their requests
// (dmzproxy.RememberHello), and resumes no session of a domain getCert has
// no certificate for: a resumed handshake picks no certificate.
func configForClient(conf *tls.Config, d tlsDomains,
) func(*tls.ClientHelloInfo) (*tls.Config, error) {
	noResume := conf.Clone()
	noResume.SessionTicketsDisabled = true
	unserved, hybridOnly := refusingConfigs()
	// read now: the engine sets the certificates of conf again as it starts,
	// when the QUIC listener already takes handshakes
	anyDomain := len(conf.Certificates) != 0

	return func(chi *tls.ClientHelloInfo) (*tls.Config, error) {
		ns, ok := d.terminates(chi.ServerName)
		if !ok {
			return unserved, nil
		}

		if d.isBlocked(ns, chi) {
			return nil, errBlocked
		}

		if d.classical != nil && d.classical(ns, chi.SupportedCurves) {
			return hybridOnly, nil
		}

		dmzproxy.RememberHello(chi, ns)
		if d.accepted != nil {
			d.accepted(ns, chi)
		}

		if anyDomain {
			return nil, nil
		}

		if cert, err := d.getCert(chi); err == nil && cert != nil {
			return nil, nil
		}

		return noResume, nil
	}
}

// refusingConfigs the configs a handshake fails with: unserved has no
// certificate to pick, which gives unrecognized_name; hybridOnly no group
// in common with a client that has no hybrid, which gives
// handshake_failure. An error of GetConfigForClient would give
// internal_error.
func refusingConfigs() (unserved, hybridOnly *tls.Config) {
	unserved = &tls.Config{
		MinVersion:             tls.VersionTLS13,
		SessionTicketsDisabled: true,
	}

	hybridOnly = unserved.Clone()
	hybridOnly.CurvePreferences = szhttp.TLSHybrids()

	return unserved, hybridOnly
}

// isBlocked reports whether the client of chi is blocked in namespace ns.
func (d tlsDomains) isBlocked(ns string, chi *tls.ClientHelloInfo) bool {
	return d.blocked != nil && chi.Conn != nil &&
		d.blocked(ns, chi.Conn.RemoteAddr())
}

func newEngine(conf *settingpb.Config) dmzproxy.Engine {

	// set engine for edge server
	switch conf.GetFlag().GetEngine() {
	case "hertz":
		return dmzproxy.Hertz(conf)
	case "quic":
		return dmzproxy.Quic(conf)
	case "std":
		return dmzproxy.Standard(conf)
	default:
		return dmzproxy.Standard(conf)
	}
}

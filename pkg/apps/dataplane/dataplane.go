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

// Package dataplane drops the packets of the blocked networks and of the
// floods, and counts the bandwidth of the resources, in front of an edge.
package dataplane

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szlog/sdklog"
	"github.com/sentinez/core/szgrpc"
	"github.com/sentinez/core/szgrpc/client/connection"
	dataplanepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/dataplane/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/sentinez/sentinez/internal/dmz/dmztransport"
	"github.com/sentinez/sentinez/pkg/network"
	"google.golang.org/grpc"
	"google.golang.org/grpc/keepalive"
)

// _minPing the most often an edge may ping: it keeps one call open, and
// pings to notice it broke.
const _minPing = 10 * time.Second

// New returns the dataplane of conf. It requires the client certificate of
// the internal CA when SZ_TLS_* are set. opts are the options of its gRPC
// server, at least the authorization of interceptor.ServiceOptions: without
// it any caller can tell whose a connection is.
func New(conf *settingpb.Config, opts []grpc.ServerOption) (*Server, error) {
	secure, err := connection.TLSFromConfig(conf).ServerOptions()
	if err != nil {
		return nil, fmt.Errorf("dataplane: tls: %w", err)
	}

	opts = append(slices.Concat(opts, secure),
		grpc.ChainUnaryInterceptor(operatorOnly),
		grpc.KeepaliveEnforcementPolicy(
			keepalive.EnforcementPolicy{MinTime: _minPing}))

	return &Server{conf: conf, grpc: szgrpc.New(opts...)}, nil
}

// Server attaches the eBPF programs and serves the DataPlaneService.
type Server struct {
	grpc *szgrpc.Server
	conf *settingpb.Config

	// nil until Start set them
	mu       sync.Mutex
	stopped  bool
	transp   *dmztransport.Context
	handover handover
	exporter *sdklog.Exporter
	firewall *firewall
	reporter *reporter
}

// errStopped the server was stopped before it started.
var errStopped = errors.New("dataplane: stopped")

// Start attaches the programs to SZ_DATAPLANE_INTERFACE, then serves gRPC.
func (s *Server) Start() error {
	if err := s.setup(); err != nil {
		return err
	}

	return s.grpc.Serve(s.conf,
		szgrpc.WithDiscorvery(false),
		szgrpc.WithAddress(s.conf.GetDefault(
			settingpb.Sz_SZ_ADDRESS, defaults.DataplaneAddress)),
	)
}

// Stop ends the calls, exports the bandwidth of the last period, leaves what
// is of no known resource yet to the next dataplane, then detaches and unloads
// the programs.
func (s *Server) Stop(ctx context.Context) error {
	// an edge keeps its call open: there is no end of it to wait for
	s.grpc.AsServer().Stop()
	err := s.grpc.Shutdown(ctx)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopped = true

	if s.reporter != nil {
		s.reporter.stop()
		s.reporter = nil
	}

	if s.firewall != nil {
		s.firewall.stop()
		s.firewall = nil
	}

	err = errors.Join(err, s.exporter.Shutdown(ctx))
	s.exporter = nil

	if s.transp != nil {
		if saveErr := s.handover.save(s.transp); saveErr != nil {
			szlog.Errorf("dataplane: handover: %v", saveErr)
		}

		err = errors.Join(err, s.transp.Close())
		s.transp = nil
	}

	return err
}

// setup attaches the programs, starts the firewall and the reporter, and
// registers the service. What it started before an error, Stop releases.
func (s *Server) setup() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stopped {
		return errStopped
	}

	var err error
	s.handover = handoverOf(interfaceOf(s.conf))
	if s.transp, err = attach(s.conf, s.handover); err != nil {
		return err
	}

	if s.exporter, err = sdklog.New(s.conf); err != nil {
		return err
	}

	node, err := os.Hostname()
	if err != nil {
		return fmt.Errorf("dataplane: node: %w", err)
	}

	if s.firewall, err = startFirewall(s.conf, s.transp, node); err != nil {
		return err
	}

	m := newMeter(s.transp, time.Now)
	s.reporter = startReporter(s.conf, s.exporter, m, s.transp, node)

	dataplanepb.RegisterDataPlaneServiceServer(
		s.grpc.AsServer(), &service{meter: m, firewall: s.firewall})

	return nil
}

// startFirewall runs the firewall of table, with the blocks of conf, until
// stop. Its events are system logs: they are of no resource.
func startFirewall(conf *settingpb.Config, table blockTable,
	node string) (*firewall, error) {
	key := settingpb.Sz_SZ_DATAPLANE_BLOCKLIST

	networks, err := networksOf(conf, key)
	if err != nil {
		return nil, err
	}

	fw := newFirewall(table, time.Now, szlog.NewLog(
		dataplanepb.GetMetaDataplaneServiceKey(),
		typepb.LogType_LOG_TYPE_IPBLOCK, szlog.LevelInfo), node)

	for _, network := range networks {
		if err := fw.block(network, 0, "", key.String()); err != nil {
			return nil, fmt.Errorf("%s: %s: %w", key, network, err)
		}
	}

	fw.start()

	return fw, nil
}

// interfaceOf the name of the interface of conf.
func interfaceOf(conf *settingpb.Config) string {
	return conf.GetDefault(settingpb.Sz_SZ_DATAPLANE_INTERFACE,
		defaults.DataplaneInterface)
}

// attach the programs of conf to its interface, going on with what the
// dataplane before left in left.
func attach(conf *settingpb.Config,
	left handover) (*dmztransport.Context, error) {
	opts, err := optionsOf(conf)
	if err != nil {
		return nil, err
	}

	allowed, err := networksOf(conf, settingpb.Sz_SZ_DATAPLANE_ALLOWLIST)
	if err != nil {
		return nil, err
	}

	name := interfaceOf(conf)

	iface, err := network.GetInterface(name)
	if err != nil {
		return nil, fmt.Errorf("dataplane: interface %s: %w", name, err)
	}

	transp, err := dmztransport.NewContext(opts)
	if err != nil {
		return nil, err
	}

	if err := attachTo(transp, iface.Index, allowed, left); err != nil {
		return nil, errors.Join(err, transp.Close())
	}

	szlog.Infof("dataplane: attached to %s, edge port %d, an IP is blocked "+
		"for %s past %d packets/s or %d connections/s (0: no limit)", name,
		opts.EdgePort, opts.Flood.Ban, opts.Flood.Packets,
		opts.Flood.Connections)

	return transp, nil
}

// resumeFrom adds what left has to table, before any packet is counted. It
// failing loses that traffic only.
func resumeFrom(left handover, table pendingTable) {
	n, err := left.resume(table)
	if err != nil {
		szlog.Errorf("dataplane: handover: %v", err)
	}

	if n != 0 {
		szlog.Infof("dataplane: goes on with the traffic of %d "+
			"connections not told yet", n)
	}
}

// attachTo attaches the programs of transp to the interface, which never drop
// the packets of allowed, once transp has the traffic of left.
func attachTo(transp *dmztransport.Context, ifIndex int,
	allowed []netip.Prefix, left handover) error {
	resumeFrom(left, transp)

	for _, network := range allowed {
		if err := transp.Allow(network); err != nil {
			return err
		}
	}

	if err := transp.Attach(ifIndex); err != nil {
		return err
	}

	if err := left.drop(); err != nil {
		szlog.Errorf("dataplane: handover: %v", err)
	}

	return nil
}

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

// Package dmztransport loads the sentinez eBPF objects and drives them:
// attaching the programs, and reading and writing its maps.
package dmztransport

import (
	"errors"
	"fmt"
	"time"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/link"
	"github.com/cilium/ebpf/rlimit"
	sentinezbpf "github.com/sentinez/bpf/sentinez"
)

// Context the loaded eBPF objects, and their links once attached. Close
// releases both.
type Context struct {
	obj   *sentinezbpf.SzObjects
	links []link.Link
	flood FloodLimits
	// idleAfter the one of Options
	idleAfter time.Duration
	// epoch the time the clock of the programs started at
	epoch time.Time
	// resumed what Resume added to the pending flows
	resumed Counter
}

// Options what the programs are loaded with.
type Options struct {
	// EdgePort the port of the edge, TCP and UDP.
	EdgePort uint16
	Flood    FloodLimits
	// IdleAfter how long a flow that is not tracked carries nothing before
	// its Stats are of a closed connection, and dropped; more than 0.
	IdleAfter time.Duration
}

// NewContext loads the eBPF objects into the kernel.
func NewContext(opts Options) (*Context, error) {
	if err := rlimit.RemoveMemlock(); err != nil {
		return nil, fmt.Errorf("dmztransport: remove memlock: %w", err)
	}

	spec, err := sentinezbpf.LoadSz()
	if err != nil {
		return nil, fmt.Errorf("dmztransport: load spec: %w", err)
	}

	for name, value := range map[string]any{
		sentinezbpf.SzVarEdgePort:         opts.EdgePort,
		sentinezbpf.SzVarFloodPackets:     opts.Flood.Packets,
		sentinezbpf.SzVarFloodConnections: opts.Flood.Connections,
		sentinezbpf.SzVarFloodBanNs:       uint64(opts.Flood.Ban),
		sentinezbpf.SzVarIdleNs:           uint64(opts.IdleAfter),
	} {
		if err := spec.Variables[name].Set(value); err != nil {
			return nil, fmt.Errorf("dmztransport: %s: %w", name, err)
		}
	}

	now, err := monotonic()
	if err != nil {
		return nil, err
	}

	var objs sentinezbpf.SzObjects
	if err := spec.LoadAndAssign(&objs, nil); err != nil {
		return nil, fmt.Errorf("dmztransport: load objects: %w", err)
	}

	return &Context{
		obj: &objs, flood: opts.Flood, idleAfter: opts.IdleAfter,
		epoch: time.Now().Add(-time.Duration(now)),
	}, nil
}

// Attach attaches the programs to the interface of index ifIndex: the
// firewall in XDP, and the monitor in TC, both ways (tcx, Linux 6.6). On an
// error Close detaches those attached.
func (ctx *Context) Attach(ifIndex int) error {
	xdp, err := link.AttachXDP(link.XDPOptions{
		Program:   ctx.obj.SzMain,
		Interface: ifIndex,
	})
	if err != nil {
		return fmt.Errorf("dmztransport: attach xdp: %w", err)
	}

	ctx.links = append(ctx.links, xdp)

	for _, tcx := range []link.TCXOptions{
		{Program: ctx.obj.SzIngress, Attach: ebpf.AttachTCXIngress},
		{Program: ctx.obj.SzEgress, Attach: ebpf.AttachTCXEgress},
	} {
		tcx.Interface = ifIndex

		l, err := link.AttachTCX(tcx)
		if err != nil {
			return fmt.Errorf("dmztransport: attach %s: %w",
				tcx.Attach, err)
		}

		ctx.links = append(ctx.links, l)
	}

	return nil
}

// Close detaches the programs, then unloads the objects.
func (ctx *Context) Close() error {
	errs := make([]error, 0, len(ctx.links)+1)
	for _, l := range ctx.links {
		errs = append(errs, l.Close())
	}

	errs = append(errs, ctx.obj.Close())

	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("dmztransport: close: %w", err)
	}

	return nil
}

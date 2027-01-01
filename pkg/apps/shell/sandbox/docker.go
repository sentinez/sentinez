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

package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"

	"github.com/sentinez/common/szlog"
)

const (
	// DefaultRuntime gVisor: the sandbox does not reach the kernel of the
	// host.
	DefaultRuntime = "runsc"

	// _label on what szshell makes: the name of its container.
	_label = "sentinez.shell.owner"
	// _labelId the id of the sandbox.
	_labelId = "sentinez.shell.id"
	_prefix  = "sentinez-shell-"
	// _noContainer the owner when szshell runs on the host.
	_noContainer = "host"
)

var (
	_ Runtime = (*Docker)(nil)
	_ Sandbox = (*box)(nil)
)

// Options of the sandboxes of Docker.
type Options struct {
	// Image of the sandboxes.
	Image string
	// Runtime of the engine that runs them, DefaultRuntime if empty.
	Runtime string
	// Container szshell runs in, "" on the host.
	Container string
}

// Docker makes the sandboxes as containers of the Docker Engine of the
// host.
type Docker struct {
	engine *engine
	opts   Options
}

// NewDocker returns the Runtime of opts.
func NewDocker(opts Options) *Docker {
	if opts.Runtime == "" {
		opts.Runtime = DefaultRuntime
	}

	return &Docker{engine: newEngine(_dockerSocket), opts: opts}
}

// Check implements [Runtime].
func (d *Docker) Check(ctx context.Context) error {
	var info struct{ Runtimes map[string]json.RawMessage }
	err := d.engine.call(ctx, http.MethodGet, "/info", nil, nil, &info)
	if err != nil {
		return err
	}

	if _, ok := info.Runtimes[d.opts.Runtime]; !ok {
		return fmt.Errorf("docker has no runtime %q", d.opts.Runtime)
	}

	if d.opts.Runtime != DefaultRuntime {
		szlog.Warnf("shell: the sandboxes run on %q, not %s: for "+
			"development only", d.opts.Runtime, DefaultRuntime)
	}

	if d.opts.Container == "" {
		szlog.Warnf("shell: not in a container: the sandboxes reach the " +
			"open ports of this host: for development only")
	}

	err = d.engine.call(ctx, http.MethodGet,
		"/images/"+d.opts.Image+"/json", nil, nil, nil)
	if err != nil {
		return fmt.Errorf("image %q: %w", d.opts.Image, err)
	}

	return nil
}

func (d *Docker) owner() string {
	if d.opts.Container == "" {
		return _noContainer
	}

	return d.opts.Container
}

func (d *Docker) labels(id string) map[string]string {
	return map[string]string{_label: d.owner(), _labelId: id}
}

// Prepare implements [Runtime].
func (d *Docker) Prepare(ctx context.Context, id string) (Sandbox, error) {
	b := &box{docker: d, id: id, name: _prefix + id}

	err := d.engine.call(ctx, http.MethodPost, "/networks/create", nil,
		d.network(b.name, id), nil)
	if err != nil {
		// the engine may have made it past the end of ctx: Sweep
		return nil, fmt.Errorf("network: %w", err)
	}

	if err := b.join(ctx); err != nil {
		return nil, errors.Join(err, b.Close(context.WithoutCancel(ctx)))
	}

	return b, nil
}

type networkSpec struct {
	Name     string
	Driver   string
	Internal bool
	Options  map[string]string
	Labels   map[string]string
}

// network a network without a way out. In a container szshell joins it, so
// that the host needs no address on it.
func (d *Docker) network(name, id string) networkSpec {
	spec := networkSpec{Name: name, Driver: "bridge", Internal: true,
		Labels: d.labels(id)}
	if d.opts.Container != "" {
		spec.Options = map[string]string{
			"com.docker.network.bridge.gateway_mode_ipv4": "isolated",
		}
	}

	return spec
}

// labelled what the engine lists: a container or a network.
type labelled struct {
	Id     string
	Labels map[string]string
}

// Sweep implements [Runtime].
func (d *Docker) Sweep(ctx context.Context,
	live func(id string) bool) error {
	filters, err := json.Marshal(map[string][]string{
		"label": {_label + "=" + d.owner()},
	})
	if err != nil {
		return err
	}

	query := url.Values{"filters": {string(filters)}, "all": {"1"}}
	left := make(map[string]struct{})

	for _, path := range []string{"/containers/json", "/networks"} {
		var found []labelled
		err := d.engine.call(ctx, http.MethodGet, path, query, nil, &found)
		if err != nil {
			return err
		}

		for _, f := range found {
			if id := f.Labels[_labelId]; id != "" && !live(id) {
				left[id] = struct{}{}
			}
		}
	}

	var errs []error
	for id := range left {
		szlog.Infof("shell: sandbox %s left behind, removed", id)
		b := &box{docker: d, id: id, name: _prefix + id}
		errs = append(errs, b.Close(ctx))
	}

	return errors.Join(errs...)
}

// box a sandbox: a container and its network, both called name.
type box struct {
	docker *Docker
	id     string
	name   string
	relay  netip.Addr
	subnet netip.Prefix
}

func (b *box) Relay() netip.Addr { return b.relay }

func (b *box) Subnet() netip.Prefix { return b.subnet }

// networkState what the engine tells of a network.
type networkState struct {
	IPAM struct {
		Config []struct{ Subnet, Gateway string }
	}
	Containers map[string]struct{ Name, IPv4Address string }
}

// join puts szshell on the network of b, and finds its address there.
func (b *box) join(ctx context.Context) error {
	self := b.docker.opts.Container
	if self != "" {
		err := b.docker.engine.call(ctx, http.MethodPost,
			"/networks/"+b.name+"/connect", nil,
			map[string]string{"Container": self}, nil)
		if err != nil {
			return fmt.Errorf("join the network: %w", err)
		}
	}

	var state networkState
	err := b.docker.engine.call(ctx, http.MethodGet, "/networks/"+b.name,
		nil, nil, &state)
	if err != nil {
		return fmt.Errorf("network: %w", err)
	}

	return b.locate(&state, self)
}

// locate reads the subnet of b and the address of szshell on it: the one of
// the container self, else of the host, the gateway.
func (b *box) locate(state *networkState, self string) error {
	if len(state.IPAM.Config) == 0 {
		return errors.New("the network has no subnet")
	}

	conf := state.IPAM.Config[0]
	subnet, err := netip.ParsePrefix(conf.Subnet)
	if err != nil {
		return fmt.Errorf("subnet of the network: %w", err)
	}

	addr := conf.Gateway
	if self != "" {
		addr = ""
		for _, c := range state.Containers {
			if c.Name == self {
				addr = c.IPv4Address
			}
		}
	}

	relay, err := parseHost(addr)
	if err != nil {
		return fmt.Errorf("address of szshell on the network: %w", err)
	}
	b.subnet, b.relay = subnet, relay

	return nil
}

// parseHost the address of s, which may have the length of its subnet.
func parseHost(s string) (netip.Addr, error) {
	if p, err := netip.ParsePrefix(s); err == nil {
		return p.Addr(), nil
	}

	return netip.ParseAddr(s)
}

// Start implements [Sandbox].
func (b *box) Start(ctx context.Context, env []string) (Terminal, error) {
	engine := b.docker.engine

	err := engine.call(ctx, http.MethodPost, "/containers/create",
		url.Values{"name": {b.name}}, b.container(env), nil)
	if err != nil {
		return nil, fmt.Errorf("container: %w", err)
	}

	// before it starts, not to miss its first lines
	s, err := engine.attach(ctx, b.name)
	if err != nil {
		return nil, err
	}

	err = engine.call(ctx, http.MethodPost,
		"/containers/"+b.name+"/start", nil, nil, nil)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("container: %w", err), s.Close())
	}

	return &terminal{stream: s, box: b}, nil
}

// Close implements [Sandbox]. What is gone already is no error.
func (b *box) Close(ctx context.Context) error {
	engine := b.docker.engine

	errs := []error{engine.call(ctx, http.MethodDelete,
		"/containers/"+b.name, url.Values{"force": {"1"}, "v": {"1"}}, nil,
		nil)}

	if self := b.docker.opts.Container; self != "" {
		err := engine.call(ctx, http.MethodPost,
			"/networks/"+b.name+"/disconnect", nil,
			map[string]any{"Container": self, "Force": true}, nil)
		if err != nil {
			// not on it: the removal tells when it matters
			szlog.Debugf("shell: leave the network %s: %v", b.name, err)
		}
	}

	errs = append(errs, engine.call(ctx, http.MethodDelete,
		"/networks/"+b.name, nil, nil, nil))

	for i, err := range errs {
		if isGone(err) {
			errs[i] = nil
		}
	}

	return errors.Join(errs...)
}

type terminal struct {
	*stream
	box *box
}

// Resize implements [Terminal].
func (t *terminal) Resize(ctx context.Context, cols, rows uint16) error {
	return t.box.docker.engine.call(ctx, http.MethodPost,
		"/containers/"+t.box.name+"/resize", url.Values{
			"w": {strconv.Itoa(int(cols))}, "h": {strconv.Itoa(int(rows))},
		}, nil, nil)
}

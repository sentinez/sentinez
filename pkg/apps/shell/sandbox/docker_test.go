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

//go:build docker

package sandbox

import (
	"bufio"
	"cmp"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// These tests run sandboxes on the Docker of the host, with the image
// alpine, on SHELL_TEST_RUNTIME (runc by default, which proves nothing of
// gVisor):
//
//	docker pull alpine
//	SHELL_TEST_RUNTIME=runsc go test -tags docker ./pkg/apps/shell/sandbox/

const (
	_testImage = "alpine"
	_port      = "8443"
	_open      = "OPEN"
	_shut      = "SHUT"
)

func testContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel)

	return ctx
}

// standIn a container in the place of the one of szshell, which answers on
// _port, and its Docker.
func standIn(t *testing.T) *Docker {
	t.Helper()

	name := fmt.Sprintf("sentinez-shell-test-%d", time.Now().UnixNano())
	d := NewDocker(Options{Image: _testImage, Container: name,
		Runtime: cmp.Or(os.Getenv("SHELL_TEST_RUNTIME"), "runc")})
	ctx := testContext(t)
	require.NoError(t, d.Check(ctx))

	require.NoError(t, d.engine.call(ctx, http.MethodPost,
		"/containers/create", url.Values{"name": {name}}, map[string]any{
			"Image": _testImage,
			"Cmd":   []string{"nc", "-lk", "-p", _port, "-e", "true"},
		}, nil))
	t.Cleanup(func() {
		assert.NoError(t, d.engine.call(context.Background(),
			http.MethodDelete, "/containers/"+name,
			url.Values{"force": {"1"}}, nil, nil))
	})
	require.NoError(t, d.engine.call(ctx, http.MethodPost,
		"/containers/"+name+"/start", nil, nil, nil))

	return d
}

type shell struct {
	Sandbox
	term  Terminal
	lines *bufio.Scanner
}

func startShell(t *testing.T, d *Docker, id string) *shell {
	t.Helper()

	ctx := testContext(t)
	box, err := d.Prepare(ctx, id)
	require.NoError(t, err)
	t.Cleanup(func() {
		assert.NoError(t, box.Close(context.Background()))
	})

	term, err := box.Start(ctx, []string{"SZ_EDGE_NODE=edge-1"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = term.Close() })
	stop := context.AfterFunc(ctx, func() { _ = term.Close() })
	t.Cleanup(func() { stop() })

	return &shell{Sandbox: box, term: term,
		lines: bufio.NewScanner(term)}
}

// run runs command and returns what it prints.
func (s *shell) run(t *testing.T, command string) string {
	t.Helper()

	// the quotes keep the echo of the line from looking like its output
	_, err := fmt.Fprintf(s.term,
		"echo 'BE''GIN'; %s; echo 'E''ND'\n", command)
	require.NoError(t, err)

	var out []string
	begun := false
	for s.lines.Scan() {
		switch line := strings.TrimSpace(s.lines.Text()); {
		case line == "BEGIN":
			begun = true
		case line == "END":
			return strings.Join(out, "\n")
		case begun:
			out = append(out, line)
		}
	}
	require.Fail(t, "the shell ended", "%v", s.lines.Err())

	return ""
}

func (s *shell) reach(t *testing.T, host, port string) string {
	t.Helper()

	return s.run(t, fmt.Sprintf(
		"nc -z -w 2 %s %s >/dev/null 2>&1 && echo %s || echo %s",
		host, port, _open, _shut))
}

// hostPort a port open on every address of this host.
func hostPort(t *testing.T) string {
	t.Helper()

	ln, err := net.Listen("tcp4", "0.0.0.0:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()

	_, port, err := net.SplitHostPort(ln.Addr().String())
	require.NoError(t, err)

	return port
}

func TestDocker_Network(t *testing.T) {
	d, port := standIn(t), hostPort(t)
	s, other := startShell(t, d, "a"), startShell(t, d, "b")

	assert.Equal(t, _open, s.reach(t, "edge", _port), "its relay")
	assert.Equal(t, _shut, s.reach(t, other.Relay().String(), _port),
		"the relay of another shell")
	assert.Equal(t, _shut, s.reach(t, "1.1.1.1", "443"), "the Internet")
	assert.Equal(t, _shut, s.reach(t, "172.17.0.1", port),
		"the host, by the default bridge")

	// what would be the gateway of its network
	gateway := s.Subnet().Masked().Addr().Next()
	for range 3 {
		if gateway != s.Relay() {
			assert.Equal(t, _shut, s.reach(t, gateway.String(), port),
				"the host at %s", gateway)
		}
		gateway = gateway.Next()
	}

	assert.Equal(t, "none",
		s.run(t, "nslookup example.com >/dev/null 2>&1 || echo none"))
}

// TestDocker_OnHost is why szshell in production runs in a container; it
// also shows that the checks of TestDocker_Network can fail.
func TestDocker_OnHost(t *testing.T) {
	port := hostPort(t)
	d := NewDocker(Options{Image: _testImage,
		Runtime: cmp.Or(os.Getenv("SHELL_TEST_RUNTIME"), "runc")})
	s := startShell(t, d, fmt.Sprintf("test%d", time.Now().UnixNano()))

	assert.Equal(t, _open, s.reach(t, "edge", port))
	assert.Equal(t, _shut, s.reach(t, "1.1.1.1", "443"))
}

func TestDocker_Container(t *testing.T) {
	s := startShell(t, standIn(t), "a")

	tests := []struct {
		name, give, want string
	}{
		{"user", "id -u", "1000"},
		{"env", "echo $SZ_EDGE_NODE", "edge-1"},
		{"root file system", "touch /x 2>/dev/null || echo no", "no"},
		{"home", "touch /home/shell/x && echo yes", "yes"},
		{"tmp", "touch /tmp/x && echo yes", "yes"},
		{"capabilities", "grep CapBnd /proc/self/status | cut -f2",
			"0000000000000000"},
		{"privileges", "grep NoNewPrivs /proc/self/status | cut -f2", "1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, s.run(t, tt.give))
		})
	}

	require.NoError(t, s.term.Resize(t.Context(), 101, 33))
	assert.Equal(t, "33 101", s.run(t, "stty size"))
}

// sandboxes the ids of the sandboxes of d left on the host.
func sandboxes(t *testing.T, d *Docker) []string {
	t.Helper()

	var ids []string
	require.NoError(t, d.Sweep(t.Context(), func(id string) bool {
		ids = append(ids, id)

		return true // removes none
	}))

	return ids
}

func TestDocker_Sweep(t *testing.T) {
	d := standIn(t)
	startShell(t, d, "a")
	startShell(t, d, "b")
	// a container and a network each
	require.ElementsMatch(t, []string{"a", "a", "b", "b"}, sandboxes(t, d))

	require.NoError(t, d.Sweep(t.Context(),
		func(id string) bool { return id == "b" }))
	assert.ElementsMatch(t, []string{"b", "b"}, sandboxes(t, d))
}

func TestDocker_Check(t *testing.T) {
	for _, give := range []Options{
		{Image: _testImage, Runtime: "no-such-runtime"},
		{Image: "sentinez/no-such-image", Runtime: "runc"},
	} {
		assert.Error(t, NewDocker(give).Check(testContext(t)), "%+v", give)
	}
}

func TestParseHost(t *testing.T) {
	want := netip.MustParseAddr("172.18.0.2")
	for _, give := range []string{"172.18.0.2", "172.18.0.2/16"} {
		got, err := parseHost(give)
		require.NoError(t, err)
		assert.Equal(t, want, got)
	}

	_, err := parseHost("")
	assert.Error(t, err)
}

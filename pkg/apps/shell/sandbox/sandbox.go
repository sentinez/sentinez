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

// Package sandbox runs the sandboxes of the shells: a container each, alone
// on a network where only the relay of its shell answers.
package sandbox

import (
	"context"
	"io"
	"net/netip"
)

// Runtime makes the sandboxes.
type Runtime interface {
	// Check fails when no sandbox could start.
	Check(ctx context.Context) error
	// Prepare makes the network of the sandbox id. The caller closes what
	// it returns.
	Prepare(ctx context.Context, id string) (Sandbox, error)
	// Sweep removes what is left of the sandboxes live does not know.
	Sweep(ctx context.Context, live func(id string) bool) error
}

// Sandbox a sandbox, not started until Start.
type Sandbox interface {
	// Relay the address the relay of the shell listens on, reached by the
	// sandbox only as the host "edge".
	Relay() netip.Addr
	// Subnet the network of the sandbox.
	Subnet() netip.Prefix
	// Start starts the shell with env, KEY=value, and returns its terminal.
	Start(ctx context.Context, env []string) (Terminal, error)
	// Close removes the sandbox and its network.
	Close(ctx context.Context) error
}

// Terminal the terminal of a shell; a Read ends with io.EOF once the shell
// exited.
type Terminal interface {
	io.ReadWriteCloser
	Resize(ctx context.Context, cols, rows uint16) error
}

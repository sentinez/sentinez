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

const (
	// _user of the image, without a name of the host.
	_user = "1000:1000"
	// _tmpfs the options of the only folders the shell writes to.
	_tmpfs = "rw,nosuid,nodev,size=32m,mode=0700,uid=1000,gid=1000"

	_memoryBytes = 256 << 20
	_nanoCpus    = 500_000_000
	_pids        = 128
)

type containerSpec struct {
	Image      string
	User       string
	Env        []string
	Hostname   string
	Labels     map[string]string
	Tty        bool
	OpenStdin  bool
	StdinOnce  bool
	HostConfig hostConfig

	AttachStdin, AttachStdout, AttachStderr bool
}

type hostConfig struct {
	Runtime        string
	NetworkMode    string
	ExtraHosts     []string
	ReadonlyRootfs bool
	Tmpfs          map[string]string
	CapDrop        []string
	SecurityOpt    []string
	Init           bool
	Memory         int64
	// MemorySwap the memory and the swap: as Memory, no swap.
	MemorySwap int64
	NanoCpus   int64
	PidsLimit  int64
	LogConfig  logConfig
}

type logConfig struct{ Type string }

// container what the shell runs in: nothing of the host, no privilege, and
// no trace on the disk of what it prints.
func (b *box) container(env []string) containerSpec {
	return containerSpec{
		Image: b.docker.opts.Image, User: _user, Env: env,
		Hostname: "shell", Labels: b.docker.labels(b.id),
		Tty: true, OpenStdin: true, StdinOnce: true,
		AttachStdin: true, AttachStdout: true, AttachStderr: true,
		HostConfig: hostConfig{
			Runtime:        b.docker.opts.Runtime,
			NetworkMode:    b.name,
			ExtraHosts:     []string{"edge:" + b.relay.String()},
			ReadonlyRootfs: true,
			Tmpfs: map[string]string{
				"/home/shell": _tmpfs, "/tmp": _tmpfs,
			},
			CapDrop:     []string{"ALL"},
			SecurityOpt: []string{"no-new-privileges"},
			Init:        true,
			Memory:      _memoryBytes,
			MemorySwap:  _memoryBytes,
			NanoCpus:    _nanoCpus,
			PidsLimit:   _pids,
			LogConfig:   logConfig{Type: "none"},
		},
	}
}

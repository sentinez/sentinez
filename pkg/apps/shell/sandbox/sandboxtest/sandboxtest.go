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

// Package sandboxtest fakes the shell of a sandbox in the tests.
package sandboxtest

import "net"

// Echo returns the terminal of a shell that prints back what is typed, and
// exits on "exit", or once the terminal is closed.
func Echo() net.Conn {
	term, shell := net.Pipe()
	go func() {
		defer func() { _ = shell.Close() }()
		buf := make([]byte, 64)
		for {
			n, err := shell.Read(buf)
			if err != nil || string(buf[:n]) == "exit" {
				return
			}
			_, _ = shell.Write(buf[:n])
		}
	}()

	return term
}

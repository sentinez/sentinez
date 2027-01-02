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

package sandboxtest

import (
	"bufio"
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Runtime the runtime of the tests on Docker: SHELL_TEST_RUNTIME, or runc,
// which proves nothing of gVisor.
func Runtime() string {
	return cmp.Or(os.Getenv("SHELL_TEST_RUNTIME"), "runc")
}

// Shell types commands in the terminal of a shell.
type Shell struct {
	term  io.Writer
	lines *bufio.Scanner
}

// NewShell returns the Shell of term, closed with ctx or the test.
func NewShell(ctx context.Context, t *testing.T,
	term io.ReadWriteCloser) *Shell {
	t.Helper()

	t.Cleanup(func() { _ = term.Close() })
	stop := context.AfterFunc(ctx, func() { _ = term.Close() })
	t.Cleanup(func() { stop() })

	return &Shell{term: term, lines: bufio.NewScanner(term)}
}

// Banner returns what the shell printed when it started.
func (s *Shell) Banner(t *testing.T) string {
	t.Helper()
	s.enter(t, "echo '@@''ready'")

	return s.until(t, "@@ready")
}

// Run runs command and returns what it prints, its lines trimmed.
func (s *Shell) Run(t *testing.T, command string) string {
	t.Helper()
	s.enter(t, "echo '@@''begin'; "+command+"; echo '@@''end'")
	s.until(t, "@@begin")

	return s.until(t, "@@end")
}

// enter types line. The terminal echoes it: a quote inside a mark keeps
// the echo from looking like the mark.
func (s *Shell) enter(t *testing.T, line string) {
	t.Helper()
	_, err := fmt.Fprintln(s.term, line)
	require.NoError(t, err)
}

// until returns the lines before the one with mark.
func (s *Shell) until(t *testing.T, mark string) string {
	t.Helper()

	var out []string
	for s.lines.Scan() {
		line := strings.TrimSpace(s.lines.Text())
		if strings.Contains(line, mark) {
			return strings.Join(out, "\n")
		}
		out = append(out, line)
	}
	require.Fail(t, "the shell ended", "%v\n%q", s.lines.Err(), out)

	return ""
}

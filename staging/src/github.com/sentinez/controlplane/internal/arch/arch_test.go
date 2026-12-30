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

// Package arch checks that the business logic is isolated from the
// implementations of the database.
package arch

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const _module = "github.com/sentinez/controlplane/"

const _dbx = "github.com/sentinez/common/szstorage/dbx"

// _helpers the packages of dbx anyone may import, as they reach no database.
// The others, those to come included, are implementations of it.
var _helpers = []string{
	_dbx, _dbx + "/dbxtest", _dbx + "/histogram", _dbx + "/query",
}

// _drivers what the implementations are made of, with the packages below.
var _drivers = []string{
	"github.com/Masterminds/squirrel",
	"github.com/jackc/pgx",
	"github.com/jmoiron/sqlx",
}

// _schema the tables, described for the implementations.
const _schema = _module + "pkg/schema"

// _wiring the packages that know both sides: the implementations of the
// repos and the event storage helpers, the factories and the modules that
// start them. Every other package is business logic, those to come included.
var _wiring = []*regexp.Regexp{
	regexp.MustCompile(`^apps/[^/]+/v1$`),
	regexp.MustCompile(`^apps/[^/]+/v1/factory$`),
	regexp.MustCompile(`^apps/[^/]+/v1/repos/.+`),
	regexp.MustCompile(`^apps/collector/v1/storage/.+`),
	regexp.MustCompile(`^pkg/schema$`),
}

func isLogic(pkg string) bool {
	rel := strings.TrimPrefix(pkg, _module)

	return !slices.ContainsFunc(_wiring, func(re *regexp.Regexp) bool {
		return re.MatchString(rel)
	})
}

func isImplementation(pkg string) bool {
	if pkg == _schema ||
		strings.HasPrefix(pkg, _dbx) && !slices.Contains(_helpers, pkg) {
		return true
	}

	return slices.ContainsFunc(_drivers, func(driver string) bool {
		return pkg == driver || strings.HasPrefix(pkg, driver+"/")
	})
}

// depsOf the packages of the module, and all those each imports, however
// far.
func depsOf(t *testing.T) map[string][]string {
	t.Helper()

	cmd := exec.Command("go", "list", "-f",
		`{{.ImportPath}} {{join .Deps " "}}`, "./...")
	cmd.Dir = "../.."
	out, err := cmd.Output()
	require.NoError(t, err)

	deps := map[string][]string{}
	for line := range strings.Lines(string(out)) {
		pkgs := strings.Fields(line)
		deps[pkgs[0]] = pkgs[1:]
	}

	return deps
}

// readSources reads the sources go list does, as go test caches the result
// of a test until a file it read itself changes. The common module is beside
// this one in the monorepo only.
func readSources(t *testing.T) {
	t.Helper()

	roots := []string{"../../apps", "../../pkg", "../../../common"}
	for _, root := range roots {
		err := filepath.WalkDir(root,
			func(file string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() || path.Ext(file) != ".go" {
					return err
				}
				_, err = os.ReadFile(file)

				return err
			})
		if !errors.Is(err, fs.ErrNotExist) {
			require.NoError(t, err)
		}
	}
}

// TestBusinessLogicKnowsNoImplementation: neither the business logic nor
// anything it imports, however far, is an implementation of the database.
// It reaches them through the interfaces of dbx and of the repos packages,
// which the factories fill.
func TestBusinessLogicKnowsNoImplementation(t *testing.T) {
	readSources(t)

	var checked int
	for pkg, deps := range depsOf(t) {
		if !isLogic(pkg) {
			continue
		}
		checked++

		t.Run(strings.TrimPrefix(pkg, _module), func(t *testing.T) {
			for _, dep := range deps {
				assert.False(t, isImplementation(dep),
					"%s imports %s", pkg, dep)
			}
		})
	}

	// a layout that changed must not leave the test without packages
	assert.Greater(t, checked, 20)
}

// _eventRepos the repos of the analytic events, written on the port
// eventstore; _eventStorage the port and the helpers they share.
const (
	_eventRepos   = "apps/collector/v1/repos/"
	_eventStorage = "apps/collector/v1/storage/"
)

// _engines the packages an engine of the event storage is made of: only its
// own package and the one that picks it may import them.
var _engines = []string{
	_dbx + "/postgres", _dbx + "/timescale", _dbx + "/clickhouse",
	_dbx + "/stmt", "github.com/jackc/pgx", "github.com/ClickHouse/",
}

// _engineWiring the packages of the event repos that may import an engine.
var _engineWiring = []string{
	_eventStorage + "eventstore/timescale",
	_eventStorage + "eventstore/engines",
}

// isEventStorage whether rel, relative to the module, is a repo of the
// analytic events or a package of their storage.
func isEventStorage(rel string) bool {
	return strings.HasPrefix(rel, _eventRepos) ||
		strings.HasPrefix(rel, _eventStorage)
}

func isEngine(pkg string) bool {
	return slices.ContainsFunc(_engines, func(engine string) bool {
		return strings.HasPrefix(pkg, engine)
	})
}

// TestEventReposKnowNoEngine: the repos of the analytic events, and what
// they import, however far, reach no engine of the event storage: they use
// the port of eventstore, which an adapter of eventstore/<engine>
// implements, and eventstore/engines picks.
func TestEventReposKnowNoEngine(t *testing.T) {
	readSources(t)

	var checked int
	for pkg, deps := range depsOf(t) {
		rel := strings.TrimPrefix(pkg, _module)
		if !isEventStorage(rel) || slices.Contains(_engineWiring, rel) {
			continue
		}
		checked++

		t.Run(rel, func(t *testing.T) {
			for _, dep := range deps {
				assert.False(t, isEngine(dep), "%s imports %s", pkg, dep)
			}
		})
	}

	assert.Greater(t, checked, 10)
}

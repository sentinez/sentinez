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

package dataplane

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	szstdtransport "github.com/sentinez/sentinez/internal/szstd/transport"
)

// _handoverDir where a dataplane that stops leaves what the next one goes on
// with. Emptied by a reboot, which ends the connections too.
const _handoverDir = "/run/sentinez"

// pendingTable has what the connections carried that no edge told yet: a
// szstdtransport.Context.
type pendingTable interface {
	Pending(visit func(szstdtransport.Flow, szstdtransport.Stats)) error
	Resume(flow szstdtransport.Flow, stats szstdtransport.Stats) error
}

var _ pendingTable = (*szstdtransport.Context)(nil)

// handover is the file a dataplane leaves to the next one of its interface:
// the traffic of the connections no edge told it yet, such as those whose
// client just moved to another network. The edge tells them to the next one.
type handover struct {
	path string
	now  func() time.Time
}

type handoverFile struct {
	At    time.Time      `json:"at"`
	Flows []handoverFlow `json:"flows"`
}

type handoverFlow struct {
	Flow  szstdtransport.Flow  `json:"flow"`
	Stats szstdtransport.Stats `json:"stats"`
}

func handoverOf(ifName string) handover {
	return handover{now: time.Now,
		path: filepath.Join(_handoverDir, "dataplane-"+ifName+".json")}
}

// save writes the pending traffic of table.
func (h handover) save(table pendingTable) error {
	flows := make(map[szstdtransport.Flow]szstdtransport.Stats)

	err := table.Pending(func(flow szstdtransport.Flow,
		stats szstdtransport.Stats) {
		flows[flow] = stats
	})
	if err != nil {
		return err
	}

	file := handoverFile{At: h.now(),
		Flows: make([]handoverFlow, 0, len(flows))}
	for flow, stats := range flows {
		file.Flows = append(file.Flows, handoverFlow{flow, stats})
	}

	data, err := json.Marshal(file)
	if err != nil {
		return err
	}

	return h.write(data)
}

// write replaces the file at once: it has the addresses of clients, for its
// owner only.
func (h handover) write(data []byte) error {
	if err := os.MkdirAll(filepath.Dir(h.path), 0o700); err != nil {
		return err
	}

	temp := h.path + ".tmp"
	if err := os.WriteFile(temp, data, 0o600); err != nil {
		return err
	}

	return os.Rename(temp, h.path)
}

// resume adds the traffic of the file to table and returns how many
// connections it is of. Older than _idleAfter it is left out: those
// connections are closed, and their addresses may be of others.
func (h handover) resume(table pendingTable) (int, error) {
	data, err := os.ReadFile(h.path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}

	if err != nil {
		return 0, err
	}

	var file handoverFile
	if err := json.Unmarshal(data, &file); err != nil {
		return 0, fmt.Errorf("%s: %w", h.path, err)
	}

	if h.now().Sub(file.At) >= _idleAfter {
		return 0, nil
	}

	for i, f := range file.Flows {
		if err := table.Resume(f.Flow, f.Stats); err != nil {
			return i, err
		}
	}

	return len(file.Flows), nil
}

// drop removes the file, not to count it twice.
func (h handover) drop() error {
	err := os.Remove(h.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return err
}

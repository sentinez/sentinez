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

package ctl

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/sentinez/common/szdef/proxyconfig"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/spf13/cobra"
)

func (a *app) editCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "edit",
		Short: "Change a setting in $VISUAL or $EDITOR",
	}

	var w waiter
	setting := &cobra.Command{
		Use:   "setting <resource>",
		Short: "Change the setting of a resource",
		Args:  cobra.ExactArgs(1),
		RunE: a.run(func(cmd *cobra.Command, args []string) error {
			return a.editSetting(cmd, args[0], w)
		}),
	}
	w.register(setting)
	cmd.AddCommand(setting)

	return cmd
}

func (a *app) editSetting(cmd *cobra.Command, resource string,
	w waiter) error {
	cur, err := a.writable(cmd.Context(), resource)
	if err != nil {
		return err
	}

	before, err := proxyconfig.Marshal(cur.GetManaged().GetSetting())
	if err != nil {
		return err
	}

	path, err := writeTemp(before)
	if err != nil {
		return err
	}

	resp, err := a.storeEdited(cmd, path, before, cur)
	if err != nil {
		return fmt.Errorf("%w\nyour changes are in %s", err, path)
	}
	_ = os.Remove(path)

	if resp.GetUnchanged() {
		return printf(cmd, "setting/%s unchanged\n", resource)
	}
	noteTakeover(cmd, cur, resp)

	if err := printf(cmd, "setting/%s edited\n", resource); err != nil {
		return err
	}

	return a.written(cmd.Context(), w, resp)
}

// writeTemp writes data to a new file only the user reads.
func writeTemp(data []byte) (string, error) {
	f, err := os.CreateTemp("", "szctl-*.yaml")
	if err != nil {
		return "", err
	}

	_, err = f.Write(data)

	return f.Name(), errors.Join(err, f.Close())
}

// storeEdited opens the file of path, holding before, in the editor and
// stores the setting it then holds, over cur.
func (a *app) storeEdited(cmd *cobra.Command, path string, before []byte,
	cur *getResponse) (*edgepb.PutSettingResponse, error) {
	if err := openEditor(cmd, path); err != nil {
		return nil, err
	}

	after, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	if bytes.Equal(before, after) {
		return &edgepb.PutSettingResponse{Unchanged: true}, nil
	}

	setting, err := proxyconfig.Parse(after)
	if err != nil {
		return nil, err
	}

	r, id := setting.GetIngress().GetResource(),
		cur.GetSummary().GetResourceId()
	if r == nil {
		return nil, errNoResource
	}

	if r.Id = cmp.Or(r.GetId(), id); r.GetId() != id {
		return nil, fmt.Errorf("the id of the resource changed from %q "+
			"to %q: use apply for another resource", id, r.GetId())
	}

	resp, err := a.put(cmd.Context(), setting, revisionOf(cur), false)

	return resp, staleError(err)
}

func openEditor(cmd *cobra.Command, path string) error {
	editor := cmp.Or(os.Getenv("VISUAL"), os.Getenv("EDITOR"), "vi")

	// through the shell: the variable may hold arguments
	run := exec.CommandContext(cmd.Context(), "sh", "-c", editor+` "$1"`,
		"sh", path)
	run.Stdin, run.Stdout, run.Stderr = os.Stdin, os.Stdout, os.Stderr

	if err := run.Run(); err != nil {
		return fmt.Errorf("editor %q: %w", editor, err)
	}

	return nil
}

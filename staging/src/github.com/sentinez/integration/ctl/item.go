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
	"fmt"
	"io"

	"github.com/sentinez/common/szdef/proxyconfig"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/spf13/cobra"
	"google.golang.org/protobuf/proto"
)

func (a *app) deleteCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "delete",
		Short: "Delete a setting of szctl, or a rule of a setting",
	}

	var w waiter
	setting := &cobra.Command{
		Use:   "setting <resource>",
		Short: "Delete a setting: the one of proxy.yaml, if any, is back",
		Args:  cobra.ExactArgs(1),
		RunE: a.run(func(cmd *cobra.Command, args []string) error {
			return a.deleteSetting(cmd, args[0], w)
		}),
	}
	w.register(setting)
	cmd.AddCommand(setting)

	for _, s := range sections() {
		cmd.AddCommand(a.itemCmd(s, "Delete", "deleted",
			s.remove))
	}

	return cmd
}

func (a *app) deleteSetting(cmd *cobra.Command, resource string,
	w waiter) error {
	cur, err := a.managed(cmd.Context(), resource)
	if err != nil {
		return err
	}

	id := cur.GetResourceId()
	_, err = write(cmd.Context(), a.client, edgeClient.DeleteSetting,
		&edgepb.DeleteSettingRequest{
			ResourceId: id, ExpectedRevision: cur.GetRevision(),
		})
	if err != nil {
		return staleError(err)
	}

	if err := printf(cmd, "setting/%s deleted\n", resource); err != nil {
		return err
	}

	return a.deleted(cmd.Context(), w, id)
}

// toggleCmd the command name, enable or disable.
func (a *app) toggleCmd(name string, on bool) *cobra.Command {
	title := map[bool]string{true: "Enable", false: "Disable"}[on]
	cmd := &cobra.Command{Use: name, Short: title + " a rule of a setting"}

	for _, s := range sections() {
		if s.toggle == nil {
			continue
		}

		cmd.AddCommand(a.itemCmd(s, title, name+"d",
			func(st *edgepb.Setting, ref string) error {
				items := s.get(st)

				i, err := s.find(items, ref)
				if err != nil {
					return err
				}
				s.toggle(items[i], on)

				return nil
			}))
	}

	return cmd
}

// itemCmd the command that runs change on the item of s its argument names;
// done tells it did.
func (a *app) itemCmd(s section, title, done string,
	change func(st *edgepb.Setting, ref string) error) *cobra.Command {
	var (
		resource string
		w        waiter
	)
	cmd := &cobra.Command{
		Use:   s.item + " <id|name>",
		Short: title + " a " + s.item + " of a resource",
		RunE: a.run(func(cmd *cobra.Command, args []string) error {
			ref := ""
			if len(args) > 0 {
				ref = args[0]
			} else if !s.single {
				return errNoRef
			}

			return a.changeItem(cmd, resource, w, done, itemLabel(s, ref),
				func(st *edgepb.Setting) error { return change(st, ref) })
		}),
	}

	cmd.Args = cobra.MaximumNArgs(1)
	if s.single {
		cmd.Use, cmd.Args = s.item, cobra.NoArgs
	} else if s.item != s.name {
		cmd.Aliases = []string{s.name}
	}
	addResource(cmd, &resource)
	w.register(cmd)

	return cmd
}

func itemLabel(s section, ref string) string {
	if ref == "" {
		return s.item
	}

	return s.item + "/" + ref
}

// changeItem runs change on the setting of resource and tells what was done
// to the item of label.
func (a *app) changeItem(cmd *cobra.Command, resource string, w waiter,
	done, label string, change func(*edgepb.Setting) error) error {
	resp, err := a.change(cmd, resource, change)
	if err != nil {
		return err
	}

	if resp.GetUnchanged() {
		done = "unchanged"
	}

	if err := printf(cmd, "%s %s\n", label, done); err != nil {
		return err
	}

	return a.written(cmd.Context(), w, resp)
}

func (a *app) setCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "set",
		Short: "Add a rule to a setting, or replace it",
	}

	for _, s := range sections() {
		cmd.AddCommand(a.setItemCmd(s))
	}

	return cmd
}

func (a *app) setItemCmd(s section) *cobra.Command {
	var (
		resource, file string
		w              waiter
	)
	cmd := &cobra.Command{
		Use:   s.item + " -f <file|->",
		Short: "Add a " + s.item + ", or replace the one of its id or name",
		Args:  cobra.NoArgs,
		RunE: a.run(func(cmd *cobra.Command, _ []string) error {
			items, err := readItems(cmd.InOrStdin(), s, file)
			if err != nil {
				return err
			}

			return a.setItems(cmd, s, resource, items, w)
		}),
	}
	if s.item != s.name {
		cmd.Aliases = []string{s.name}
	}
	addResource(cmd, &resource)
	cmd.Flags().StringVarP(&file, "file", "f", "",
		"YAML of a "+s.item+" as in proxy.yaml, or - for stdin")
	w.register(cmd)

	return cmd
}

// readItems the items of s in file, one per document.
func readItems(stdin io.Reader, s section, file string) ([]proto.Message,
	error) {
	if file == "" {
		return nil, errNoFile
	}

	data, err := readFile(stdin, file)
	if err != nil {
		return nil, err
	}

	var items []proto.Message
	for n, doc := range proxyconfig.Documents(data) {
		m, err := s.parse(doc)
		if err != nil {
			return nil, fmt.Errorf("%s: document %d: %w", file, n, err)
		}

		items = append(items, m)
	}

	if len(items) == 0 || (s.single && len(items) > 1) {
		return nil, fmt.Errorf("%s: %d %s, want one", file, len(items),
			s.name)
	}

	return items, nil
}

func (a *app) setItems(cmd *cobra.Command, s section, resource string,
	items []proto.Message, w waiter) error {
	done := make([]string, len(items))
	resp, err := a.change(cmd, resource, func(st *edgepb.Setting) error {
		return upsertAll(st, s, items, done)
	})
	if err != nil {
		return err
	}

	for i, m := range items {
		if resp.GetUnchanged() {
			done[i] = "unchanged"
		}

		ref := itemName(m)
		if ref == "" {
			ref = itemId(m)
		}

		err := printf(cmd, "%s %s\n", itemLabel(s, ref), done[i])
		if err != nil {
			return err
		}
	}

	return a.written(cmd.Context(), w, resp)
}

// upsertAll puts items in st and tells in done what became of each.
func upsertAll(st *edgepb.Setting, s section, items []proto.Message,
	done []string) error {
	for i, m := range items {
		// a copy: a second try starts from the file again
		created, err := s.upsert(st, proto.Clone(m))
		if err != nil {
			return err
		}

		done[i] = "configured"
		if created {
			done[i] = "created"
		}
	}

	return nil
}

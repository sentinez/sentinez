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
	"context"
	"fmt"
	"strconv"
	"sync"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/spf13/cobra"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

func (a *app) statusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the edge behind each endpoint",
		Args:  cobra.NoArgs,
		RunE:  a.run(a.status),
	}
}

func (a *app) status(cmd *cobra.Command, _ []string) error {
	t := newTable("ENDPOINT", "NODE", "ZONE", "CLUSTERED", "READY", "ERROR")

	answers := a.statuses(cmd.Context())

	down := 0
	for i, e := range a.client.endpoints {
		s, err := answers[i].resp, answers[i].err
		if err != nil {
			down++
			t.add(e.addr, "", "", "", "", status.Convert(err).Message())

			continue
		}

		t.add(e.addr, s.GetNode(), s.GetZone(),
			strconv.FormatBool(s.GetClustered()),
			strconv.FormatBool(s.GetReady()), "")
	}

	if err := t.write(cmd.OutOrStdout()); err != nil {
		return err
	}

	if down > 0 {
		return fmt.Errorf("%d of %d endpoints did not answer", down,
			len(a.client.endpoints))
	}

	return nil
}

type statusAnswer struct {
	resp *edgepb.StatusResponse
	err  error
}

// statuses asks every endpoint at once, as one that is down takes the whole
// timeout; the answers are in their order.
func (a *app) statuses(ctx context.Context) []statusAnswer {
	answers := make([]statusAnswer, len(a.client.endpoints))

	var wg sync.WaitGroup
	for i, e := range a.client.endpoints {
		wg.Go(func() {
			answers[i].resp, answers[i].err = call(ctx, a.client, e,
				edgeClient.Status, &edgepb.StatusRequest{})
		})
	}
	wg.Wait()

	return answers
}

func (a *app) getCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "get",
		Short: "Show the settings, or the rules of one",
	}

	var format string
	settings := &cobra.Command{
		Use:     "settings [<resource>]",
		Aliases: []string{"setting"},
		Short:   "Show the settings, or the one of a resource",
		Long: "Show the settings, or the one of a resource, named by its " +
			"id, its namespace or its domain.",
		Args: cobra.MaximumNArgs(1),
		RunE: a.run(func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return a.listSettings(cmd, format)
			}

			return a.getSetting(cmd, args[0], format)
		}),
	}
	addOutput(settings, &format)
	cmd.AddCommand(settings)

	for _, s := range sections() {
		cmd.AddCommand(a.getItemsCmd(s))
	}

	return cmd
}

func (a *app) listSettings(cmd *cobra.Command, given string) error {
	format, err := formatOf(given, _formatTable)
	if err != nil {
		return err
	}

	resp, err := read(cmd.Context(), a.client, edgeClient.ListSettings,
		&edgepb.ListSettingsRequest{TenantId: a.tenant})
	if err != nil {
		return err
	}

	if format == _formatTable {
		return summaryTable(resp.GetSettings()).write(cmd.OutOrStdout())
	}

	settings, err := a.fetchAll(cmd, resp.GetSettings())
	if err != nil {
		return err
	}

	return writeSettings(cmd.OutOrStdout(), format, settings)
}

// fetchAll the settings the edges serve of the resources of summaries.
func (a *app) fetchAll(cmd *cobra.Command,
	summaries []*edgepb.SettingSummary) ([]*edgepb.Setting, error) {
	var settings []*edgepb.Setting
	seen := make(map[string]struct{})

	for _, s := range summaries {
		id := s.GetResourceId()
		// one of a lower source, which the edges do not serve
		if s.GetState() == edgepb.SettingState_SETTING_STATE_SHADOWED {
			continue
		}

		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}

		resp, err := a.fetch(cmd.Context(), id)
		if status.Code(err) == codes.NotFound {
			// deleted since the list
			continue
		}
		if err != nil {
			return nil, err
		}

		settings = append(settings, resp.GetManaged().GetSetting())
	}

	return settings, nil
}

func summaryTable(settings []*edgepb.SettingSummary) *table {
	t := newTable("RESOURCE", "TENANT", "NAMESPACE", "DOMAIN", "SOURCE",
		"STATE", "REVISION", "ERROR")
	for _, s := range settings {
		revision := ""
		if s.GetRevision() > 0 {
			revision = strconv.FormatUint(s.GetRevision(), 10)
		}

		t.add(s.GetResourceId(), s.GetTenantId(), s.GetNamespace(),
			s.GetDomain(), enumText(s.GetSource(), "SETTING_SOURCE_"),
			enumText(s.GetState(), "SETTING_STATE_"), revision, s.GetError())
	}

	return t
}

func (a *app) getSetting(cmd *cobra.Command, resource, given string) error {
	format, err := formatOf(given, _formatYAML)
	if err != nil {
		return err
	}

	resp, err := a.fetch(cmd.Context(), resource)
	if err != nil {
		return err
	}

	if format == _formatTable {
		return summaryTable([]*edgepb.SettingSummary{resp.GetSummary()}).
			write(cmd.OutOrStdout())
	}

	return writeSettings(cmd.OutOrStdout(), format,
		[]*edgepb.Setting{resp.GetManaged().GetSetting()})
}

func (a *app) getItemsCmd(s section) *cobra.Command {
	var resource, format string
	cmd := &cobra.Command{
		Use:   s.name + " [<id|name>]",
		Short: "Show the " + s.name + " of a resource",
		Args:  cobra.MaximumNArgs(1),
		RunE: a.run(func(cmd *cobra.Command, args []string) error {
			return a.getItems(cmd, s, resource, format, args)
		}),
	}

	if s.single {
		cmd.Use, cmd.Args = s.name, cobra.NoArgs
	} else if s.item != s.name {
		cmd.Aliases = []string{s.item}
	}
	addResource(cmd, &resource)
	addOutput(cmd, &format)

	return cmd
}

func addResource(cmd *cobra.Command, resource *string) {
	cmd.Flags().StringVarP(resource, "resource", "r", "",
		"id, namespace or domain of the resource")
	// fails for an unknown flag only
	_ = cmd.MarkFlagRequired("resource")
}

func (a *app) getItems(cmd *cobra.Command, s section, resource, given string,
	args []string) error {
	fallback := _formatTable
	if s.single || len(args) > 0 {
		fallback = _formatYAML
	}

	format, err := formatOf(given, fallback)
	if err != nil {
		return err
	}

	resp, err := a.fetch(cmd.Context(), resource)
	if err != nil {
		return err
	}

	items := s.get(resp.GetManaged().GetSetting())
	if len(args) > 0 {
		i, err := s.find(items, args[0])
		if err != nil {
			return err
		}
		items = []proto.Message{items[i]}
	}

	if format == _formatTable {
		return s.table(items).write(cmd.OutOrStdout())
	}

	return writeMessages(cmd.OutOrStdout(), format, items)
}

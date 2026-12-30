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
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/pmezard/go-difflib/difflib"
	"github.com/sentinez/common/szdef/proxyconfig"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/spf13/cobra"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

var (
	errNoSetting  = errors.New("no setting in the files")
	errNoResource = errors.New("the setting has no ingress.resource with " +
		"an id, a namespace or a domain")
)

func addFile(cmd *cobra.Command, files *[]string, usage string) {
	cmd.Flags().StringArrayVarP(files, "file", "f", nil, usage)
}

func (a *app) applyCmd() *cobra.Command {
	var (
		files  []string
		dryRun bool
		w      waiter
	)
	cmd := &cobra.Command{
		Use:   "apply -f <file|directory|->",
		Short: "Store the settings of proxy configs, separated by ---",
		Args:  cobra.NoArgs,
		RunE: a.run(func(cmd *cobra.Command, _ []string) error {
			return a.apply(cmd, files, dryRun, w)
		}),
	}
	addFile(cmd, &files, "proxy.yaml, directory of them, or - for stdin")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false,
		"check the settings on the edge, store nothing")
	w.register(cmd)

	return cmd
}

func (a *app) apply(cmd *cobra.Command, files []string, dryRun bool,
	w waiter) error {
	settings, err := readSettings(cmd.InOrStdin(), files)
	if err != nil {
		return err
	}

	// each on its own: one refused does not hold back the others
	var errs []error
	for _, s := range settings {
		if err := a.applyOne(cmd, s, dryRun, w); err != nil {
			errs = append(errs, fmt.Errorf("setting/%s: %w", nameOf(s), err))
		}
	}

	return errors.Join(errs...)
}

func (a *app) applyOne(cmd *cobra.Command, s *edgepb.Setting, dryRun bool,
	w waiter) error {
	cur, err := a.target(cmd.Context(), s)
	if err != nil {
		return err
	}

	resp, err := a.put(cmd.Context(), s, revisionOf(cur), dryRun)
	if err != nil {
		return staleError(err)
	}

	verb := "configured"
	switch {
	case resp.GetUnchanged():
		verb = "unchanged"
	case revisionOf(cur) == 0:
		verb = "created"
	}

	if dryRun {
		return printf(cmd, "setting/%s %s (dry run)\n",
			nameOf(resp.GetManaged().GetSetting()), verb)
	}
	noteTakeover(cmd, cur, resp)

	err = printf(cmd, "setting/%s %s\n",
		nameOf(resp.GetManaged().GetSetting()), verb)
	if err != nil {
		return err
	}

	return a.written(cmd.Context(), w, resp)
}

// staleError err, or what to do about it when another client wrote the
// setting meanwhile.
func staleError(err error) error {
	if status.Code(err) == codes.Aborted {
		return fmt.Errorf("changed by another client meanwhile, look at it "+
			"and try again: %w", err)
	}

	return err
}

// target the setting s replaces, an empty one for none. It gives s, when it
// lacks them, the id of the resource it replaces and the tenant of the
// flags.
func (a *app) target(ctx context.Context, s *edgepb.Setting,
) (*getResponse, error) {
	r := s.GetIngress().GetResource()

	resource := cmp.Or(r.GetId(), r.GetNamespace(), r.GetDomain())
	if resource == "" {
		return nil, errNoResource
	}

	if err := a.checkTenant(s); err != nil {
		return nil, err
	}

	cur, err := a.writable(ctx, resource)
	if status.Code(err) == codes.NotFound {
		return &getResponse{}, nil
	}
	if err != nil {
		return nil, err
	}

	r.Id = cmp.Or(r.GetId(), cur.GetSummary().GetResourceId())

	return cur, nil
}

// checkTenant fails for a setting of another tenant than the one of the
// flags; one without a tenant takes it.
func (a *app) checkTenant(s *edgepb.Setting) error {
	if a.tenant == "" {
		return nil
	}

	if s.Metadata == nil {
		s.Metadata = &edgepb.Metadata{}
	}

	s.Metadata.TenantId = cmp.Or(s.Metadata.GetTenantId(), a.tenant)
	if held := s.Metadata.GetTenantId(); held != a.tenant {
		return fmt.Errorf("the setting is of the tenant %q, not %q", held,
			a.tenant)
	}

	return nil
}

func (a *app) diffCmd() *cobra.Command {
	var files []string
	cmd := &cobra.Command{
		Use:   "diff -f <file|directory|->",
		Short: "Show what apply would change",
		Args:  cobra.NoArgs,
		RunE: a.run(func(cmd *cobra.Command, _ []string) error {
			settings, err := readSettings(cmd.InOrStdin(), files)
			if err != nil {
				return err
			}

			for _, s := range settings {
				if err := a.diff(cmd, s); err != nil {
					return fmt.Errorf("setting/%s: %w", nameOf(s), err)
				}
			}

			return nil
		}),
	}
	addFile(cmd, &files, "proxy.yaml, directory of them, or - for stdin")

	return cmd
}

// diff compares the setting the edges serve with s as the edge would store
// it, the ids and defaults it lacks filled.
func (a *app) diff(cmd *cobra.Command, s *edgepb.Setting) error {
	cur, err := a.target(cmd.Context(), s)
	if err != nil {
		return err
	}

	resp, err := a.put(cmd.Context(), s, revisionOf(cur), true /* dryRun */)
	if err != nil {
		return staleError(err)
	}

	before, after := cur.GetManaged().GetSetting(),
		resp.GetManaged().GetSetting()
	if proto.Equal(before, after) {
		return nil
	}

	old, err := diffLines(before)
	if err != nil {
		return err
	}

	next, err := diffLines(after)
	if err != nil {
		return err
	}

	return difflib.WriteUnifiedDiff(cmd.OutOrStdout(), difflib.UnifiedDiff{
		A: old, B: next, Context: 3,
		FromFile: "edge/" + nameOf(after), ToFile: "file/" + nameOf(after),
	})
}

func diffLines(s *edgepb.Setting) ([]string, error) {
	if s == nil {
		return nil, nil
	}

	data, err := proxyconfig.Marshal(s)

	return difflib.SplitLines(string(data)), err
}

// readSettings the settings of files: proxy configs, directories of them,
// or "-" for stdin.
func readSettings(stdin io.Reader, files []string) ([]*edgepb.Setting,
	error) {
	if len(files) == 0 {
		return nil, errNoFile
	}

	var settings []*edgepb.Setting
	for _, name := range files {
		paths, err := expand(name)
		if err != nil {
			return nil, err
		}

		for _, path := range paths {
			data, err := readFile(stdin, path)
			if err != nil {
				return nil, err
			}

			found, err := proxyconfig.ParseAll(data)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			settings = append(settings, found...)
		}
	}

	if len(settings) == 0 {
		return nil, errNoSetting
	}

	return settings, nil
}

// expand the YAML files of the directory path, or path itself.
func expand(path string) ([]string, error) {
	if path == "-" {
		return []string{path}, nil
	}

	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}

	if !info.IsDir() {
		return []string{path}, nil
	}

	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}

	var paths []string
	for _, e := range entries {
		ext := filepath.Ext(e.Name())
		if !e.IsDir() && (ext == ".yaml" || ext == ".yml") {
			paths = append(paths, filepath.Join(path, e.Name()))
		}
	}

	return paths, nil
}

func readFile(stdin io.Reader, path string) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(stdin)
	}

	return os.ReadFile(path)
}

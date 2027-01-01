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
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/goccy/go-yaml"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// _defaultEndpoint the gRPC service of an edge on this host.
const _defaultEndpoint = "127.0.0.1:8443"

// profile how to reach the edges: a context of the config file, the flags
// over it.
type profile struct {
	Endpoints []string `yaml:"endpoints,omitempty"`
	CAFile    string   `yaml:"caFile,omitempty"`
	CertFile  string   `yaml:"certFile,omitempty"`
	KeyFile   string   `yaml:"keyFile,omitempty"`
	Tenant    string   `yaml:"tenant,omitempty"`
	// Insecure allows the endpoints off loopback without TLS.
	Insecure bool `yaml:"insecure,omitempty"`
}

// over p with the values o sets in place of its own. Insecure is of the
// endpoints: others need their own.
func (p profile) over(o profile) profile {
	if len(o.Endpoints) > 0 {
		p.Endpoints, p.Insecure = o.Endpoints, false
	}
	p.Insecure = p.Insecure || o.Insecure

	for dst, value := range map[*string]string{
		&p.CAFile: o.CAFile, &p.CertFile: o.CertFile,
		&p.KeyFile: o.KeyFile, &p.Tenant: o.Tenant,
	} {
		if value != "" {
			*dst = value
		}
	}

	return p
}

// configFile the contexts of the user.
type configFile struct {
	Current  string             `yaml:"current,omitempty"`
	Contexts map[string]profile `yaml:"contexts,omitempty"`
}

func (c *configFile) get(name string) (profile, error) {
	p, ok := c.Contexts[name]
	if !ok {
		return profile{}, fmt.Errorf("no context %q", name)
	}

	return p, nil
}

// profileFlags the flags of every command.
type profileFlags struct {
	given   profile
	config  string
	context string
	timeout time.Duration
}

func (f *profileFlags) register(fs *pflag.FlagSet) {
	fs.StringSliceVar(&f.given.Endpoints, "endpoints", nil,
		"gRPC addresses of the edges, comma-separated (default "+
			_defaultEndpoint+")")
	fs.StringVar(&f.given.CAFile, "tls-ca", "", "internal CA, PEM file")
	fs.StringVar(&f.given.CertFile, "tls-cert", "",
		"certificate of szctl, PEM file")
	fs.StringVar(&f.given.KeyFile, "tls-key", "",
		"key of the certificate, PEM file")
	fs.StringVarP(&f.given.Tenant, "tenant", "t", "",
		"only the settings of this tenant")
	fs.StringVar(&f.config, "config", "",
		"file of the contexts (default ~/.config/szctl/config.yaml)")
	fs.StringVar(&f.context, "context", "",
		"context to use (default the current one)")
	fs.BoolVar(&f.given.Insecure, "insecure", false,
		"allow an edge off loopback without TLS")
	fs.DurationVar(&f.timeout, "timeout", _defaultTimeout,
		"longest a call to an edge takes")
}

// path of the config file.
func (f *profileFlags) path() (string, error) {
	if f.config != "" {
		return f.config, nil
	}

	dir, err := os.UserConfigDir()

	return filepath.Join(dir, "szctl", "config.yaml"), err
}

// load the config file; an empty one when there is none.
func (f *profileFlags) load() (*configFile, error) {
	conf := &configFile{}

	path, err := f.path()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return conf, nil
	}
	if err != nil {
		return nil, err
	}

	err = yaml.UnmarshalWithOptions(data, conf, yaml.Strict())
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	return conf, nil
}

func (f *profileFlags) save(conf *configFile) error {
	path, err := f.path()
	if err != nil {
		return err
	}

	data, err := yaml.Marshal(conf)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}

	return os.WriteFile(path, data, 0o600)
}

// profile the context of the flags, else the current one, else none, with
// the flags over it.
func (f *profileFlags) profile() (profile, error) {
	conf, err := f.load()
	if err != nil {
		return profile{}, err
	}

	name := conf.Current
	if f.context != "" {
		name = f.context
	}

	var base profile
	if name != "" {
		if base, err = conf.get(name); err != nil {
			return profile{}, err
		}
	}

	p := base.over(f.given)
	if len(p.Endpoints) == 0 {
		p.Endpoints = []string{_defaultEndpoint}
	}

	return p, nil
}

func (a *app) contextCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "context",
		Short: "Manage the contexts: named endpoints, certificate, tenant",
	}

	cmd.AddCommand(
		&cobra.Command{
			Use: "list", Short: "List the contexts, * the current one",
			Args: cobra.NoArgs, RunE: a.listContexts,
		},
		&cobra.Command{
			Use:   "set <name>",
			Short: "Create a context, or change it, from the flags given",
			Args:  cobra.ExactArgs(1), RunE: a.setContext,
		},
		&cobra.Command{
			Use: "use <name>", Short: "Make a context the current one",
			Args: cobra.ExactArgs(1), RunE: a.useContext,
		},
		&cobra.Command{
			Use: "delete <name>", Short: "Delete a context",
			Args: cobra.ExactArgs(1), RunE: a.deleteContext,
		},
	)

	return cmd
}

func (a *app) listContexts(cmd *cobra.Command, _ []string) error {
	conf, err := a.flags.load()
	if err != nil {
		return err
	}

	t := newTable("", "NAME", "ENDPOINTS", "TENANT")
	for _, name := range slices.Sorted(maps.Keys(conf.Contexts)) {
		current := ""
		if name == conf.Current {
			current = "*"
		}

		p := conf.Contexts[name]
		t.add(current, name, join(p.Endpoints), p.Tenant)
	}

	return t.write(cmd.OutOrStdout())
}

func (a *app) setContext(cmd *cobra.Command, args []string) error {
	p := a.flags.given
	// read from any directory later
	for _, path := range []*string{&p.CAFile, &p.CertFile, &p.KeyFile} {
		if *path == "" {
			continue
		}

		abs, err := filepath.Abs(*path)
		if err != nil {
			return err
		}
		*path = abs
	}

	return a.changeContexts(cmd, args[0], "set",
		func(conf *configFile) error {
			if conf.Contexts == nil {
				conf.Contexts = make(map[string]profile)
			}
			conf.Contexts[args[0]] = conf.Contexts[args[0]].over(p)

			if conf.Current == "" {
				conf.Current = args[0]
			}

			return nil
		})
}

func (a *app) useContext(cmd *cobra.Command, args []string) error {
	return a.changeContexts(cmd, args[0], "is the current one",
		func(conf *configFile) error {
			if _, err := conf.get(args[0]); err != nil {
				return err
			}
			conf.Current = args[0]

			return nil
		})
}

func (a *app) deleteContext(cmd *cobra.Command, args []string) error {
	return a.changeContexts(cmd, args[0], "deleted",
		func(conf *configFile) error {
			if _, err := conf.get(args[0]); err != nil {
				return err
			}
			delete(conf.Contexts, args[0])

			if conf.Current == args[0] {
				conf.Current = ""
			}

			return nil
		})
}

func (a *app) changeContexts(cmd *cobra.Command, name, done string,
	change func(*configFile) error) error {
	conf, err := a.flags.load()
	if err != nil {
		return err
	}

	if err := change(conf); err != nil {
		return err
	}

	if err := a.flags.save(conf); err != nil {
		return err
	}

	return printf(cmd, "context/%s %s\n", name, done)
}

// Copyright 2025 Duc-Hung Ho.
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

// Package szflag parses the command line flags of the services: --mode,
// --log_level and --env_file, common to all of them, and the ones each
// service adds.
package szflag

import (
	"fmt"
	"os"

	"github.com/sentinez/common/szcodec/protobuf"
	"github.com/sentinez/core/internal/brand"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/spf13/pflag"
)

// Flag adds a flag of a service to fs, parsed into conf.
type Flag func(fs *pflag.FlagSet, conf *settingpb.Flag)

// ProxyConfig adds --proxy_config; usage tells where proxy.yaml is read
// from, a file or Consul.
func ProxyConfig(value, usage string) Flag {
	return func(fs *pflag.FlagSet, conf *settingpb.Flag) {
		fs.StringVar(&conf.ProxyConfig, settingpb.XFlag_ProxyConfig, value,
			usage)
	}
}

// TLS adds --cert_file and --cert_key_file, empty by default.
func TLS() Flag {
	return func(fs *pflag.FlagSet, conf *settingpb.Flag) {
		fs.StringVar(&conf.CertFile, settingpb.XFlag_CertFile, "",
			"TLS certificate file")
		fs.StringVar(&conf.CertKeyFile, settingpb.XFlag_CertKeyFile, "",
			"TLS certificate key")
	}
}

// Engine adds --engine.
func Engine(value string) Flag {
	return func(fs *pflag.FlagSet, conf *settingpb.Flag) {
		fs.StringVar(&conf.Engine, settingpb.XFlag_Engine, value,
			"HTTP server engine")
	}
}

// ResetSuperAdmin adds --reset_super_admin.
func ResetSuperAdmin() Flag {
	return func(fs *pflag.FlagSet, conf *settingpb.Flag) {
		fs.BoolVar(&conf.ResetSuperAdmin, settingpb.XFlag_ResetSuperAdmin,
			false, "give the super admin of SZ_ADMIN_USERNAME its role and "+
				"the password of SZ_ADMIN_PASSWORD back, and exit")
	}
}

// Parse parses the args of the process into the common flags and flags,
// and validates them; envFile is the default of --env_file. The usage shows
// the banner of the service of meta. A malformed arg or --help exits the
// process.
func Parse(meta *typepb.XMeta, envFile string,
	flags ...Flag) (*settingpb.Flag, error) {
	fs := pflag.NewFlagSet(os.Args[0], pflag.ExitOnError)
	fs.Usage = func() {
		fmt.Print(brand.Banner(meta))
		fmt.Println("Usage: <service> [Flags]")
		fs.PrintDefaults()
	}

	return parse(fs, os.Args[1:], envFile, flags)
}

func parse(fs *pflag.FlagSet, args []string, envFile string,
	flags []Flag) (*settingpb.Flag, error) {
	conf := &settingpb.Flag{}
	fs.StringVarP(&conf.EnvMode, "mode", "m", "dev",
		"run mode (dev|prod|sandbox)")
	fs.StringVar(&conf.LogLevel, settingpb.XFlag_LogLevel, "debug",
		"log level (debug|info|warn|error)")
	fs.StringVar(&conf.EnvFile, settingpb.XFlag_EnvFile, envFile,
		"environment variables config file")

	for _, add := range flags {
		add(fs, conf)
	}

	if err := fs.Parse(args); err != nil {
		return nil, fmt.Errorf("parse flags: %w", err)
	}

	if err := protobuf.Validate(conf); err != nil {
		return nil, fmt.Errorf("validate flags: %w", err)
	}

	return conf, nil
}

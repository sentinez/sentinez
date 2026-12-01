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

package szflag

import (
	"testing"

	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

func newFlagSet() *pflag.FlagSet {
	return pflag.NewFlagSet("test", pflag.ContinueOnError)
}

// allFlags every flag a service may add.
func allFlags() []Flag {
	return []Flag{
		ProxyConfig("./proxy.yaml", "proxy"),
		TLS(),
		Engine("quic"),
	}
}

func TestParseDefaults(t *testing.T) {
	tests := []struct {
		name      string
		giveFlags []Flag
		want      *settingpb.Flag
	}{
		{
			name: "common",
			want: &settingpb.Flag{
				EnvMode: "dev", LogLevel: "debug", EnvFile: "./.env",
			},
		},
		{
			name:      "service",
			giveFlags: allFlags(),
			want: &settingpb.Flag{
				EnvMode: "dev", LogLevel: "debug", EnvFile: "./.env",
				ProxyConfig: "./proxy.yaml", Engine: "quic",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parse(newFlagSet(), nil, "./.env", tt.giveFlags)
			require.NoError(t, err)
			assert.True(t, proto.Equal(tt.want, got), "got %v", got)
		})
	}
}

func TestParseArgs(t *testing.T) {
	args := []string{
		"-m", "prod", "--log_level=warn", "--env_file=e",
		"--proxy_config=p", "--cert_file=c", "--cert_key_file=k",
		"--engine=std",
	}
	want := &settingpb.Flag{
		EnvMode: "prod", LogLevel: "warn", EnvFile: "e", ProxyConfig: "p",
		CertFile: "c", CertKeyFile: "k", Engine: "std",
	}

	got, err := parse(newFlagSet(), args, "./.env", allFlags())
	require.NoError(t, err)
	assert.True(t, proto.Equal(want, got), "got %v", got)
}

func TestParseError(t *testing.T) {
	tests := []struct {
		name     string
		giveArgs []string
		wantErr  string
	}{
		{"unknown flag", []string{"--engine=std"}, "parse flags"},
		{"invalid mode", []string{"--mode=test"}, "validate flags"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parse(newFlagSet(), tt.giveArgs, "", nil)
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}

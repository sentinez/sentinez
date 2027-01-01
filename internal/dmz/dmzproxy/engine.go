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

package dmzproxy

import (
	"github.com/sentinez/contrib/httphz"
	"github.com/sentinez/core/szhttp"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	quichttpx "github.com/sentinez/sentinez/pkg/network/httpx/quic"
	stdhttpx "github.com/sentinez/sentinez/pkg/network/httpx/std"
)

// Engine the server of an HTTP engine, the options it serves with and
// the maker of its reverse proxies to the upstreams.
type Engine struct {
	Server  szhttp.Server
	Options []szhttp.ServerOption
	Reverse szhttp.ReverseMaker
}

func Hertz(conf *settingpb.Config) Engine {
	return Engine{
		Server: httphz.NewServer(conf),
		Options: []szhttp.ServerOption{
			szhttp.WithOnStdConnect(OnHertzConnect),
		},
		Reverse: httphz.AcceptReverse,
	}
}

func Standard(conf *settingpb.Config) Engine {
	return Engine{
		Server: stdhttpx.NewServer(conf),
		Options: []szhttp.ServerOption{
			szhttp.WithOnStdConnect(OnStandardConnect),
		},
		Reverse: stdhttpx.AcceptReverse,
	}
}

func Quic(conf *settingpb.Config) Engine {
	return Engine{
		Server: quichttpx.NewServer(conf),
		Options: []szhttp.ServerOption{
			szhttp.WithOnStdConnect(OnStandardConnect),
		},
		Reverse: quichttpx.AcceptReverse,
	}
}

// NewEngine the engine of the --engine flag of conf, Standard by default.
func NewEngine(conf *settingpb.Config) Engine {
	switch conf.GetFlag().GetEngine() {
	case "hertz":
		return Hertz(conf)
	case "quic":
		return Quic(conf)
	default:
		return Standard(conf)
	}
}

// Copyright 2026 Sentinéz Labs.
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

package envhandlers

import (
	"sync"

	"github.com/sentinez/common/szlog"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space"
	"github.com/sentinez/sentinez/pkg/mmdb"
	"github.com/sentinez/sentinez/pkg/option"
	"github.com/sentinez/sentinez/pkg/scale"
)

// _geoip loads the compiled-in databases once: the chains share them.
var _geoip = sync.OnceValues(func() (*mmdb.DB, error) {
	return mmdb.New(scale.GeoIP())
})

// Env holds what plugins provision themselves from: the options are
// resolved once for the whole chain.
type Env struct {
	opts   option.Options
	spaces *space.Registry
}

// NewEnv returns an Env serving spaces; opts are resolved with option.New.
func NewEnv(spaces *space.Registry, opts ...option.Option) *Env {
	return &Env{opts: option.New(opts...), spaces: spaces}
}

// Spaces returns the spaces the plugins serve the requests from.
func (e *Env) Spaces() *space.Registry {
	return e.spaces
}

// SecretKey returns the base64 encoded SZ_SECRET_KEY.
func (e *Env) SecretKey() string {
	return e.opts.SecretKey
}

// Logger returns an event logger of kind, named and leveled by the
// options and exported through their exporter.
func (e *Env) Logger(kind typepb.LogType) szlog.LogCloser {
	return szlog.NewLogCloser(
		e.opts.Named, kind, e.opts.Level, e.opts.LogOptions()...)
}

// GeoIP returns the GeoLite2 databases compiled into the binary, none
// outside the enterprise build (scale.GeoIP).
func (*Env) GeoIP() (*mmdb.DB, error) {
	return _geoip()
}

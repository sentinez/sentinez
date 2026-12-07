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

package contents

import (
	"net/http"
	"path/filepath"
	"strings"

	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szbytestr"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	"github.com/sentinez/core/szhttp/httpconst"
)

// StaticAssetsId is the chain stage name of StaticAssets.
const StaticAssetsId = "staticassets"

var _ chains.Plugin = (*StaticAssets)(nil)

// _staticExts lists the extensions of the assets marked cacheable.
var _staticExts = map[string]struct{}{
	".css": {}, ".js": {}, ".png": {}, ".jpg": {}, ".jpeg": {},
	".gif": {}, ".ico": {}, ".svg": {}, ".woff": {}, ".woff2": {},
	".ttf": {}, ".eot": {}, ".map": {},
}

type StaticAssets struct{}

func (*StaticAssets) ID() string { return StaticAssetsId }

// Handle marks a static asset (by the extension of its path) cacheable
// for an hour, when the origin said nothing of it: on a 2xx response
// without Cache-Control. The header is set before the response is sent,
// so the client and the caching stage see the same one.
func (*StaticAssets) Handle(ctx szhttp.Context, next chains.Handler) error {
	if !isStaticAsset(bytesconv.B2s(ctx.Path())) {
		return next.Handle(ctx)
	}

	done := false
	mark := func(status int) {
		done = true
		markImmutable(ctx, status)
	}

	ctx.OnResponseHeader(mark)
	err := next.Handle(ctx)

	// not sent yet (Hertz sends it once the handler returned)
	if !done {
		mark(ctx.StatusCode())
	}

	return err
}

// markImmutable sets the Cache-Control of a static asset on a response of
// status, unless it failed or the origin set its own.
func markImmutable(ctx szhttp.Context, status int) {
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return
	}

	if len(ctx.ResponseHeader()[httpconst.HeaderCacheControl]) > 0 {
		return
	}

	ctx.SetResponseHeader(szbytestr.HeaderCacheControl,
		szbytestr.ValueCacheImmutable)
}

func isStaticAsset(pathStr string) bool {
	ext := strings.ToLower(filepath.Ext(pathStr))
	_, ok := _staticExts[ext]
	return ok
}

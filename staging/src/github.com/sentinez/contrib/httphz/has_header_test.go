// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package httphz

import (
	"context"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/sentinez/core/szhttp"
	"github.com/stretchr/testify/assert"
)

// TestContextHasHeader the name of a header matches in any case.
func TestContextHasHeader(t *testing.T) {
	req := app.NewContext(0)
	req.Request.Header.Set("X-API-Key", "1")
	req.Request.Header.Set("X-Empty", "")

	ctx := NewContext(context.Background(), req, szhttp.TrustedProxies{})
	t.Cleanup(func() { _ = ctx.Close() })

	tests := []struct {
		give string
		want bool
	}{
		{give: "X-Api-Key", want: true},
		{give: "X-API-Key", want: true},
		{give: "x-api-key", want: true},
		{give: "x-empty", want: true},
		{give: "x-api"},
	}

	for _, tt := range tests {
		t.Run(tt.give, func(t *testing.T) {
			assert.Equal(t, tt.want, ctx.HasHeader([]byte(tt.give)))
		})
	}
}

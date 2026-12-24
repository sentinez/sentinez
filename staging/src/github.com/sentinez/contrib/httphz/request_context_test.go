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

// TestContextValues every value of a repeated header or query parameter,
// and the pairs url.ParseQuery rejects, as the net/http context gives them.
func TestContextValues(t *testing.T) {
	req := app.NewContext(0)
	req.Request.SetRequestURI(
		"http://a.example.com/?a=1&q=x+y&a=%zz&a=2;b&a=%4")
	req.Request.Header.Add("X-Cmd", "ok")
	req.Request.Header.Add("X-Cmd", "evil")

	ctx := NewContext(context.Background(), req, szhttp.TrustedProxies{})
	t.Cleanup(func() { _ = ctx.Close() })

	tests := []struct {
		name string
		give func(k []byte) [][]byte
		key  string
		want []string
	}{
		{"header", ctx.HeaderValues, "X-Cmd", []string{"ok", "evil"}},
		{"header, any case", ctx.HeaderValues, "x-cmd",
			[]string{"ok", "evil"}},
		{"header, missing", ctx.HeaderValues, "X-None", nil},
		{"query", ctx.QueryValues, "a",
			[]string{"1", "%zz", "2;b", "%4"}},
		{"query, one", ctx.QueryValues, "q", []string{"x y"}},
		{"query, missing", ctx.QueryValues, "b", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, v := range tt.give([]byte(tt.key)) {
				got = append(got, string(v))
			}

			assert.Equal(t, tt.want, got)
		})
	}
}

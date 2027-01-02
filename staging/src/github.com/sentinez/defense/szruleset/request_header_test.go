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

package szruleset

import (
	"testing"

	"github.com/corazawaf/coraza/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// headerContext a context whose visitor gives Host and Transfer-Encoding,
// beside their getters, as those of the edge do.
type headerContext struct{ addrContext }

func (*headerContext) URI() []byte      { return []byte("/") }
func (*headerContext) Method() []byte   { return []byte("POST") }
func (*headerContext) Protocol() string { return "HTTP/1.1" }
func (*headerContext) Host() []byte     { return []byte("a.example.com") }

func (*headerContext) HeaderValues([]byte) [][]byte {
	return [][]byte{[]byte("chunked")}
}

func (c *headerContext) VisitRequestHeaders(visit func(k, v []byte)) {
	visit([]byte("host"), c.Host())
	visit([]byte("Transfer-Encoding"), []byte("chunked"))
	visit([]byte("X-Mine"), []byte("1"))
}

// TestProcessRequestHeaderOnce the WAF gets each header once: a rule may
// count them.
func TestProcessRequestHeaderOnce(t *testing.T) {
	waf, err := coraza.NewWAF(coraza.NewWAFConfig().WithDirectives(
		"SecRuleEngine On\n" +
			`SecRule &REQUEST_HEADERS "!@eq 3" "id:1,phase:1,deny"` + "\n" +
			`SecRule &REQUEST_HEADERS:Host "!@eq 1" "id:2,phase:1,deny"`,
	))
	require.NoError(t, err)
	tx := waf.NewTransaction()
	defer func() { assert.NoError(t, tx.Close()) }()

	ctx := &headerContext{addrContext{ip: "192.0.2.1", remote: "192.0.2.1:1"}}

	assert.Nil(t, processRequestHeader(ctx, tx))
}

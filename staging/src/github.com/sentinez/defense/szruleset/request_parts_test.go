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

package szruleset

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/corazawaf/coraza/v3"
	"github.com/corazawaf/coraza/v3/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const _formData = "multipart/form-data; boundary=x"

// partsTransaction a transaction of a WAF in mode reading the bodies, for a
// request of contentType. Its rule 1 denies the query "attack" in phase 2.
func partsTransaction(t *testing.T, mode,
	contentType string) types.Transaction {
	t.Helper()

	waf, err := coraza.NewWAF(coraza.NewWAFConfig().WithDirectives(
		"SecRuleEngine " + mode + "\n" +
			"SecRequestBodyAccess On\n" +
			`SecRule ARGS_GET "@contains attack" "id:1,phase:2,deny"`,
	))
	require.NoError(t, err)

	tx := waf.NewTransaction()
	t.Cleanup(func() { assert.NoError(t, tx.Close()) })

	tx.ProcessURI("/x?a=attack", http.MethodPost, "HTTP/1.1")
	tx.AddRequestHeader("Content-Type", contentType)
	tx.ProcessRequestHeaders()

	return tx
}

// parts a multipart body of n parts of this disposition.
func parts(n int, boundary, disposition string) string {
	return strings.Repeat("--"+boundary+"\r\nContent-Disposition: "+
		"form-data; "+disposition+"\r\n\r\n\r\n", n) +
		"--" + boundary + "--\r\n"
}

// tempFiles how many files the WAF has in dir.
func tempFiles(t *testing.T, dir string) int {
	t.Helper()

	files, err := os.ReadDir(dir)
	require.NoError(t, err)

	return len(files)
}

// TestProcessRequestBodyParts a multipart body of too many parts is refused
// before the WAF creates the file of any, however the parts name it.
//
//nolint:funlen
func TestProcessRequestBodyParts(t *testing.T) {
	const file = `name="f"; filename="a"`

	tests := []struct {
		name     string
		giveType string
		giveBody string
	}{
		{"files", _formData, parts(1001, "x", file)},
		{"extended file names", _formData,
			parts(1001, "x", `name="f"; filename*=utf-8''a`)},
		{"read as fields by Go", _formData,
			parts(1001, "x", `name="f"; filename*=koi8-r''a`)},
		{"quoted printable", _formData, parts(1001, "x",
			file+"\r\nContent-Transfer-Encoding: quoted-printable")},
		{"fields then files", _formData, strings.TrimSuffix(
			parts(600, "x", `name="a"`), "--x--\r\n") +
			parts(401, "x", file)},
		{"not closed", _formData, strings.TrimSuffix(
			parts(1001, "x", file), "--x--\r\n")},
		{"bare line feeds", _formData, strings.ReplaceAll(
			parts(1001, "x", file), "\r\n", "\n")},
		{"upper case type", "Multipart/Form-Data; BOUNDARY=x",
			parts(1001, "x", file)},
		{"mixed", "multipart/mixed; boundary=x", parts(1001, "x", file)},
		{"quoted boundary", `multipart/form-data; boundary="a b"`,
			parts(1001, "a b", file)},
		{"escaped boundary", `multipart/form-data; boundary="\x\y"`,
			parts(1001, "xy", file)},
		{"extended boundary", "multipart/form-data; boundary*=utf-8''%78",
			parts(1001, "x", file)},
		{"split boundary",
			"multipart/form-data; boundary*0=x; boundary*1=y",
			parts(1001, "xy", file)},
		{"boundary of dashes", "multipart/form-data; boundary=--",
			parts(1001, "--", file)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("TMPDIR", dir)
			ctx := &bodyContext{body: []byte(tt.giveBody)}

			it, err := processRequestBody(ctx,
				partsTransaction(t, "On", tt.giveType))
			require.NoError(t, err)
			require.NotNil(t, it)
			assert.Equal(t, 0, tempFiles(t, dir))

			// not refused, its phase 2 still runs
			tx := partsTransaction(t, "DetectionOnly", tt.giveType)
			it, err = processRequestBody(ctx, tx)
			require.NoError(t, err)
			assert.Nil(t, it)
			assert.Len(t, tx.MatchedRules(), 1)
			assert.NotNil(t, detectionOnlyInterruption(tx))
			assert.Equal(t, 0, tempFiles(t, dir))
		})
	}
}

// TestProcessRequestBodyPartsPassed a body the WAF reads: 1000 parts, or no
// multipart one.
func TestProcessRequestBodyPartsPassed(t *testing.T) {
	const file = `name="f"; filename="a"`

	tests := []struct {
		name      string
		giveType  string
		giveBody  string
		wantFiles int
	}{
		{"at the limit", _formData, parts(1000, "x", file), 1000},
		{"another type", "application/octet-stream",
			parts(1001, "x", file), 0},
		{"no boundary", "multipart/form-data", parts(1001, "x", file), 0},
		{"malformed type", "multipart/form-data; boundary",
			parts(1001, "x", file), 0},
		{"another boundary", "multipart/form-data; boundary=y",
			parts(1001, "x", file), 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("TMPDIR", dir)

			tx := partsTransaction(t, "DetectionOnly", tt.giveType)
			_, err := processRequestBody(
				&bodyContext{body: []byte(tt.giveBody)}, tx)

			require.NoError(t, err)
			assert.Equal(t, 1, detectionOnlyInterruption(tx).RuleID)
			assert.Equal(t, tt.wantFiles, tempFiles(t, dir))
		})
	}
}

// TestProcessRequestBodyPartsStatus without a rule on TX:sz_parts too, the
// body is refused.
func TestProcessRequestBodyPartsStatus(t *testing.T) {
	waf, err := coraza.NewWAF(coraza.NewWAFConfig().WithDirectives(
		"SecRuleEngine On\nSecRequestBodyAccess On"))
	require.NoError(t, err)

	tx := waf.NewTransaction()
	t.Cleanup(func() { assert.NoError(t, tx.Close()) })
	tx.AddRequestHeader("Content-Type", _formData)
	tx.ProcessRequestHeaders()

	it, err := processRequestBody(&bodyContext{
		body: []byte(parts(1001, "x", `name="f"; filename="a"`))}, tx)

	require.NoError(t, err)
	require.NotNil(t, it)
	assert.Equal(t, http.StatusBadRequest, it.Status)
	assert.True(t, tx.IsInterrupted())
}

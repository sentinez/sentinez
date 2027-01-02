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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sentinez/common/szdef/proxyconfig"
	"github.com/sentinez/core/szgrpc/client/connection/connectiontest"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

const _shipped = "../../../../../../cmd/szedge/v1/proxy.yaml"

func shipped(t *testing.T) *edgepb.Setting {
	t.Helper()

	data, err := os.ReadFile(_shipped)
	require.NoError(t, err)
	s, err := proxyconfig.Parse(data)
	require.NoError(t, err)

	return s
}

func fileOf(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "file.yaml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	return path
}

func shop() *edgepb.Setting {
	return &edgepb.Setting{
		Metadata: &edgepb.Metadata{TenantId: "tnt_a"},
		Ingress: &edgepb.Ingress{Resource: &edgepb.Resource{
			Name: "shop", Namespace: "shop",
		}},
		Security: &edgepb.Security{Secrules: []*secpb.SecRule{
			{Id: "srule_1", Name: "one"},
			{Id: "srule_2", Name: "twin"},
			{Id: "srule_3", Name: "twin"},
		}},
	}
}

func rules(f *fakeEdge) []*secpb.SecRule {
	return f.setting("shop").GetSecurity().GetSecrules()
}

func TestApplyShippedProxy(t *testing.T) {
	f := newFakeEdge()
	c := newCLI(t, serve(t, f))

	assert.Equal(t, "setting/badcheese created (dry run)\n",
		c.ok("apply", "-f", _shipped, "--dry-run"))
	assert.Empty(t, f.records)

	assert.Equal(t, "setting/badcheese created\n",
		c.ok("apply", "-f", _shipped))
	assert.Equal(t, "setting/badcheese unchanged\n",
		c.ok("apply", "-f", _shipped))

	exported := c.ok("get", "setting", "badcheese")
	assert.Equal(t, "setting/badcheese unchanged\n",
		c.ok("apply", "-f", fileOf(t, exported)))
	assert.Empty(t, c.ok("diff", "-f", _shipped))
}

func TestApplyOverTheFile(t *testing.T) {
	f := newFakeEdge()
	c := newCLI(t, serve(t, f))
	s := shop()
	s.Ingress.Resource.Id = "rsrc_own"
	f.hold(_sourceFile, s)

	r := c.run("apply", "-f", fileOf(t, "setting:\n  ingress:\n"+
		"    resource: {name: shop, namespace: shop}\n"))

	require.NoError(t, r.err)
	assert.Contains(t, r.notes, "in place of the one of proxy.yaml")
	require.Len(t, f.records, 1, "it keeps the id of the resource")
	own := f.records["rsrc_own"]
	require.NotNil(t, own)
	assert.Equal(t, _sourceCtl, own.source)
}

func TestApplySeveral(t *testing.T) {
	f := newFakeEdge()
	c := newCLI(t, serve(t, f))
	doc := func(ns string) string {
		return "setting:\n  ingress:\n    resource: {name: a, namespace: " +
			ns + "}\n"
	}
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.yaml"),
		[]byte(doc("a")+"---\n"+doc("b")), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "README"),
		[]byte("no yaml: ["), 0o600))
	c.stdin = doc("c")

	assert.Equal(t, "setting/a created\nsetting/b created\n"+
		"setting/c created\n", c.ok("apply", "-f", dir, "-f", "-"))
}

const _shopFile = "setting:\n  ingress:\n    resource: {namespace: shop}\n"

var _applyFailures = []struct {
	name       string
	giveSource edgepb.SettingSource
	giveFile   string
	giveArgs   []string
	wantErr    string
}{
	{name: "centraldata", giveSource: _sourceCentral,
		giveFile: _shopFile, wantErr: "in the console"},
	{name: "no setting", giveFile: "# none\n", wantErr: "no setting"},
	{name: "no resource", giveFile: "setting: {}\n",
		wantErr: "no ingress.resource"},
	{name: "unknown field", giveFile: "setting: {nope: 1}\n",
		wantErr: "nope"},
	{name: "other tenant", giveArgs: []string{"-t", "tnt_b"},
		giveFile: "setting:\n  metadata: {tenantId: tnt_a}\n",
		wantErr:  "of the tenant"},
}

func TestApplyFails(t *testing.T) {
	for _, tt := range _applyFailures {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeEdge()
			if tt.giveSource != 0 {
				f.hold(tt.giveSource, shop())
			}
			if tt.giveArgs != nil {
				tt.giveFile += "  ingress:\n    resource: {namespace: a}\n"
			}

			r := newCLI(t, serve(t, f)).run(append([]string{"apply", "-f",
				fileOf(t, tt.giveFile)}, tt.giveArgs...)...)

			require.ErrorContains(t, r.err, tt.wantErr)
			assert.Zero(t, f.puts)
		})
	}
}

// overwrite changes the setting of shop, as another client, on each put
// left.
func overwrite(left int) func(*fakeEdge) {
	return func(f *fakeEdge) {
		if left == 0 {
			return
		}
		left--

		s := proto.CloneOf(f.setting("shop"))
		s.Metadata.TenantName = "other"
		f.hold(_sourceCtl, s)
	}
}

func TestConcurrentWrites(t *testing.T) {
	f := newFakeEdge()
	c := newCLI(t, serve(t, f))
	f.hold(_sourceCtl, shop())

	f.onPut = overwrite(2)
	c.ok("disable", "secrule", "one", "-r", "shop")
	assert.Equal(t, typepb.Status_STATUS_DISABLE, rules(f)[0].GetStatus())
	assert.Equal(t, "other",
		f.setting("shop").GetMetadata().GetTenantName(),
		"the write of the other client stays")

	f.onPut = overwrite(-1)
	r := c.run("enable", "secrule", "one", "-r", "shop")
	require.ErrorContains(t, r.err, "Aborted", "it gives up")

	f.onPut = overwrite(1)
	r = c.run("apply", "-f", fileOf(t, "setting:\n  ingress:\n"+
		"    resource: {namespace: shop}\n"))
	require.ErrorContains(t, r.err, "by another client")
}

var _itemTests = []struct {
	name     string
	giveArgs []string
	giveFile string
	want     string
	wantIds  []string
	wantErr  string
}{
	{name: "delete by name", giveArgs: []string{"delete", "secrule",
		"one"}, want: "secrule/one deleted\n",
		wantIds: []string{"srule_2", "srule_3"}},
	{name: "delete by id", giveArgs: []string{"delete", "secrules",
		"srule_3"}, want: "secrule/srule_3 deleted\n",
		wantIds: []string{"srule_1", "srule_2"}},
	{name: "ambiguous", giveArgs: []string{"delete", "secrule", "twin"},
		wantErr: "srule_2, srule_3"},
	{name: "unknown", giveArgs: []string{"disable", "secrule", "no"},
		wantErr: `secrule "no": not found`},
	{name: "no name", giveArgs: []string{"delete", "secrule"},
		wantErr: "which one"},
	{name: "replace by name", giveArgs: []string{"set", "secrule"},
		giveFile: "name: one\npriority: 7\n",
		want:     "secrule/one configured\n",
		wantIds:  []string{"srule_1", "srule_2", "srule_3"}},
	{name: "add two", giveArgs: []string{"set", "secrule"},
		giveFile: "id: srule_4\n---\nid: srule_5\n---\n# none\n",
		want:     "secrule/srule_4 created\nsecrule/srule_5 created\n",
		wantIds: []string{"srule_1", "srule_2", "srule_3", "srule_4",
			"srule_5"}},
	{name: "neither id nor name", giveArgs: []string{"set", "secrule"},
		giveFile: "priority: 7\n", wantErr: "neither id nor name"},
	{name: "a setting is no rule", giveArgs: []string{"set",
		"secrule"}, giveFile: "setting: {}\n", wantErr: "setting"},
}

func TestItems(t *testing.T) {
	for _, tt := range _itemTests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeEdge()
			c := newCLI(t, serve(t, f))
			f.hold(_sourceCtl, shop())

			args := append(tt.giveArgs, "-r", "shop")
			if tt.giveFile != "" {
				args = append(args, "-f", fileOf(t, tt.giveFile))
			}

			r := c.run(args...)
			if tt.wantErr != "" {
				require.ErrorContains(t, r.err, tt.wantErr)
				assert.Zero(t, f.puts)

				return
			}

			require.NoError(t, r.err)
			assert.Equal(t, tt.want, r.out)

			var ids []string
			for _, rule := range rules(f) {
				ids = append(ids, rule.GetId())
			}
			assert.Equal(t, tt.wantIds, ids)
		})
	}
}

// TestSectionsRoundTrip each item of the shipped proxy.yaml is got, then
// set back unchanged, whatever its section.
func TestSectionsRoundTrip(t *testing.T) {
	f := newFakeEdge()
	c := newCLI(t, serve(t, f))
	f.hold(_sourceCtl, shipped(t))

	for _, s := range sections() {
		t.Run(s.name, func(t *testing.T) {
			items := s.get(f.find("badcheese").setting)
			require.NotEmpty(t, items)
			assert.NotEmpty(t, c.ok("get", s.name, "-r", "badcheese"))

			args := []string{"get", s.item, "-r", "badcheese"}
			if !s.single {
				args = append(args, itemId(items[0]))
			}
			got := c.ok(args...)

			out := c.ok("set", s.item, "-r", "badcheese", "-f",
				fileOf(t, got))
			assert.Contains(t, out, "unchanged")

			if s.toggle == nil {
				return
			}

			args[0] = "disable"
			assert.NotContains(t, c.ok(args...), "enabled")
			state := itemStatus(s.get(f.find("badcheese").setting)[0])
			assert.Equal(t, "disable", state)

			args[0] = "delete"
			c.ok(args...)
			assert.Len(t, s.get(f.find("badcheese").setting),
				len(items)-1)
		})
	}
}

func TestSetInAnEmptySetting(t *testing.T) {
	for _, s := range sections() {
		t.Run(s.name, func(t *testing.T) {
			f := newFakeEdge()
			c := newCLI(t, serve(t, f))
			empty := shop()
			empty.Security = nil
			f.hold(_sourceCtl, empty)

			file := map[string]string{
				"location": "location: /a\n", "ruleset": "status: 1\n",
			}[s.item]
			if file == "" {
				file = "name: a\n"
			}

			out := c.ok("set", s.item, "-r", "shop", "-f", fileOf(t, file))
			assert.Contains(t, out, "created")
			assert.Len(t, s.get(f.setting("shop")), 1)
		})
	}
}

func TestDeleteSetting(t *testing.T) {
	tests := []struct {
		name    string
		give    edgepb.SettingSource
		wantErr string
	}{
		{name: "szctl", give: _sourceCtl},
		{name: "file", give: _sourceFile, wantErr: "comes from proxy.yaml"},
		{name: "centraldata", give: _sourceCentral,
			wantErr: "in the console"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeEdge()
			f.hold(tt.give, shop())

			r := newCLI(t, serve(t, f)).run("delete", "setting", "shop",
				"--wait")
			if tt.wantErr != "" {
				require.ErrorContains(t, r.err, tt.wantErr)
				assert.Len(t, f.records, 1)

				return
			}

			require.NoError(t, r.err)
			assert.Empty(t, f.records)
		})
	}
}

// The setting of szctl the database shadows would be back once the console
// deletes its own: it can be deleted before.
func TestDeleteShadowed(t *testing.T) {
	central := shop()
	central.Ingress.Resource.Id = "rsrc_console"

	f := newFakeEdge()
	id := f.hold(_sourceCtl, shop())
	kept := f.hold(_sourceCentral, central)

	newCLI(t, serve(t, f)).ok("delete", "setting", "shop", "--wait")
	assert.NotContains(t, f.records, id)
	assert.Contains(t, f.records, kept)
}

func TestWait(t *testing.T) {
	tests := []struct {
		name      string
		giveState edgepb.SettingState
		giveLag   int
		wantErr   string
	}{
		{name: "loaded late", giveState: _loaded, giveLag: 5},
		{name: "rejected",
			giveState: edgepb.SettingState_SETTING_STATE_REJECTED,
			wantErr:   "not served, rejected"},
		{name: "never",
			giveState: edgepb.SettingState_SETTING_STATE_PENDING,
			wantErr:   "did not load the change in time"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeEdge()
			f.state, f.lag = tt.giveState, tt.giveLag
			f.hold(_sourceCtl, shop())

			r := newCLI(t, serve(t, f)).run("disable", "secrule", "one",
				"-r", "shop", "--wait", "--wait-timeout", "300ms")
			if tt.wantErr != "" {
				require.ErrorContains(t, r.err, tt.wantErr)
				return
			}

			require.NoError(t, r.err)
		})
	}
}

func TestFailover(t *testing.T) {
	down, up := newFakeEdge(), newFakeEdge()
	down.down = true
	up.hold(_sourceCtl, shop())
	c := newCLI(t, serve(t, down), serve(t, up))

	assert.Contains(t, c.ok("get", "settings"), "shop")
	c.ok("disable", "secrule", "one", "-r", "shop")
	assert.Equal(t, typepb.Status_STATUS_DISABLE, rules(up)[0].GetStatus())

	r := c.run("status")
	require.ErrorContains(t, r.err, "1 of 2 endpoints")
	assert.Contains(t, r.out, "edge-1")
	assert.Contains(t, r.out, "not ready")
}

var _editTests = []struct {
	name     string
	giveEdit string
	want     string
	wantErr  string
}{
	{name: "changed", giveEdit: "sed -i s/twin/pair/",
		want: "setting/shop edited\n"},
	{name: "untouched", giveEdit: "true",
		want: "setting/shop unchanged\n"},
	{name: "invalid", giveEdit: "sed -i s/ingress/nope/",
		wantErr: "nope"},
	{name: "another resource", giveEdit: "sed -i s/rsrc_/rsrc_x/",
		wantErr: "the id of the resource changed"},
	{name: "editor fails", giveEdit: "false", wantErr: "editor"},
}

func TestEdit(t *testing.T) {
	for _, tt := range _editTests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("TMPDIR", dir)
			t.Setenv("VISUAL", tt.giveEdit)
			f := newFakeEdge()
			f.hold(_sourceCtl, shop())

			r := newCLI(t, serve(t, f)).run("edit", "setting", "shop")

			kept, err := filepath.Glob(filepath.Join(dir, "szctl-*.yaml"))
			require.NoError(t, err)
			if tt.wantErr != "" {
				require.ErrorContains(t, r.err, tt.wantErr)
				require.Len(t, kept, 1)
				assert.ErrorContains(t, r.err, kept[0])
				assert.Zero(t, f.puts)

				return
			}

			require.NoError(t, r.err)
			assert.Equal(t, tt.want, r.out)
			assert.Empty(t, kept)
		})
	}
}

func TestGetFormats(t *testing.T) {
	f := newFakeEdge()
	c := newCLI(t, serve(t, f))
	f.hold(_sourceCtl, shop())
	other := shop()
	other.Metadata.TenantId = "tnt_b"
	other.Ingress.Resource.Namespace = "blog"
	f.hold(_sourceFile, other)

	assert.Equal(t, 3, strings.Count(c.ok("get", "settings"), "\n"))
	assert.NotContains(t, c.ok("get", "settings", "-t", "tnt_b"), "shop ")

	all, err := proxyconfig.ParseAll(
		[]byte(c.ok("get", "settings", "-o", "yaml")))
	require.NoError(t, err)
	assert.Len(t, all, 2)

	assert.True(t, strings.HasPrefix(
		c.ok("get", "secrules", "-r", "shop", "-o", "json"), "[\n"))
	require.ErrorContains(t, c.run("get", "settings", "-o", "xml").err,
		"unknown output")
	require.ErrorContains(t,
		c.run("get", "setting", "shop", "-t", "tnt_b").err, "of the tenant")
}

func TestContexts(t *testing.T) {
	f := newFakeEdge()
	c := newCLI(t)
	addr := serve(t, f)

	c.ok("context", "set", "dev", "--endpoints", addr, "-t", "tnt_a")
	c.ok("context", "set", "prod", "--endpoints", "127.0.0.1:1")
	assert.Contains(t, c.ok("context", "list"), "*   dev")
	assert.Contains(t, c.ok("status"), addr)

	info, err := os.Stat(c.config)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	c.ok("context", "use", "prod")
	require.Error(t, c.run("status").err)
	assert.Contains(t, c.ok("status", "--context", "dev"), addr)

	c.ok("context", "delete", "prod")
	require.ErrorContains(t, c.run("context", "use", "prod").err,
		`no context "prod"`)
}

func TestPlaintextOffLoopback(t *testing.T) {
	// a documentation address: nothing answers there
	c := newCLI(t, "192.0.2.1")

	require.ErrorIs(t, c.run("status").err, errPlaintext)
	require.NotErrorIs(t,
		c.run("status", "--insecure", "--timeout", "10ms").err, errPlaintext)
}

func TestContextInsecure(t *testing.T) {
	c := newCLI(t)
	c.ok("context", "set", "dev", "--endpoints", "192.0.2.1", "--insecure")

	status := []string{"status", "--timeout", "10ms"}
	require.NotErrorIs(t, c.run(status...).err, errPlaintext)
	require.ErrorIs(t,
		c.run(append(status, "--endpoints", "192.0.2.2")...).err,
		errPlaintext, "another endpoint")

	c.ok("context", "set", "dev", "-t", "tnt_a")
	require.NotErrorIs(t, c.run(status...).err, errPlaintext)

	c.ok("context", "set", "dev", "--endpoints", "192.0.2.2")
	require.ErrorIs(t, c.run(status...).err, errPlaintext)
}

func TestMutualTLS(t *testing.T) {
	ca := connectiontest.NewCA(t)
	opts, err := ca.Issue(t, "sentinez.dmz.edge").ServerOptions()
	require.NoError(t, err)
	addr := serve(t, newFakeEdge(), opts...)
	mine := ca.Issue(t, "sentinez.szctl")

	c := newCLI(t, addr)
	require.Error(t, c.run("status").err, "without a certificate")

	args := []string{"status", "--tls-ca", mine.CAFile, "--tls-cert",
		mine.CertFile, "--tls-key", mine.KeyFile}
	r := c.run(args...)
	t.Log(r.out)
	require.NoError(t, r.err)

	require.ErrorContains(t, c.run(args[:3]...).err, "all required")
}

// TestEditDeleting a part of a setting szctl deleted is not changed, which
// would bring the rest back; a whole one is stored anew.
func TestEditDeleting(t *testing.T) {
	f := newFakeEdge()
	id := f.hold(_sourceCtl, shop())
	// as an edge that has not applied the deletion gives it
	f.records[id].revision = 0
	f.state = edgepb.SettingState_SETTING_STATE_PENDING

	c := newCLI(t, serve(t, f))
	r := c.run("disable", "secrule", "one", "-r", "shop")
	require.ErrorIs(t, r.err, errDeleting)
	assert.Zero(t, f.puts)
}

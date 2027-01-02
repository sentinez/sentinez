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

package dataplane

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/sentinez/common/szlog"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmztransport"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeBlocks a blockTable the test drops packets of.
type fakeBlocks struct {
	blocks map[netip.Prefix]dmztransport.Counter
	bans   map[netip.Prefix]dmztransport.Ban
	err    error
}

func (f *fakeBlocks) Block(p netip.Prefix) error {
	if f.err == nil {
		f.blocks[p] = dmztransport.Counter{}
	}

	return f.err
}

func (f *fakeBlocks) Unblock(p netip.Prefix) (dmztransport.Counter, error) {
	dropped := f.blocks[p]
	delete(f.blocks, p)

	return dropped, f.err
}

func (f *fakeBlocks) Blocks(
	visit func(netip.Prefix, dmztransport.Counter)) error {
	for p, c := range f.blocks {
		visit(p, c)
	}

	return f.err
}

func (f *fakeBlocks) Bans(visit func(dmztransport.Ban)) error {
	for _, b := range f.bans {
		visit(b)
	}

	return f.err
}

func (f *fakeBlocks) Unban(p netip.Prefix) (dmztransport.Counter, error) {
	dropped := f.bans[p].Dropped
	delete(f.bans, p)

	return dropped, f.err
}

// ban source for a flood, of id, for a minute.
func (f *fakeBlocks) ban(source string, id uint64, packets uint64,
	now time.Time) netip.Prefix {
	p := netip.MustParsePrefix(source)
	f.bans[p] = dmztransport.Ban{
		Source: p, Cause: dmztransport.BanPackets, Id: id,
		Since: now, Until: now.Add(time.Minute),
		Dropped: dmztransport.Counter{Packets: packets, Bytes: packets * 60},
	}

	return p
}

// testFirewall a firewall, and what it runs on.
type testFirewall struct {
	*firewall
	table *fakeBlocks
	clock *clock
	out   *bytes.Buffer
}

func newTestFirewall() testFirewall {
	f := testFirewall{
		table: &fakeBlocks{
			blocks: make(map[netip.Prefix]dmztransport.Counter),
			bans:   make(map[netip.Prefix]dmztransport.Ban),
		},
		clock: &clock{at: time.Unix(1000, 0)},
		out:   &bytes.Buffer{},
	}
	f.firewall = newFirewall(f.table, f.clock.now, szlog.NewLog("test",
		typepb.LogType_LOG_TYPE_IPBLOCK, szlog.LevelInfo,
		szlog.WithoutOTLP(), szlog.WithWriter(f.out)), "node-1")

	return f
}

// events the "action cidr packets" logged since the last call.
func (f testFirewall) events(t *testing.T) []string {
	t.Helper()

	var events []string
	for line := range strings.Lines(f.out.String()) {
		var entry struct {
			Kind  string
			Event struct {
				Action, Cidr, Node string
				Packets            json.Number
			}
		}
		require.NoError(t, json.Unmarshal([]byte(line), &entry), line)
		assert.Equal(t, "LOG_TYPE_IPBLOCK", entry.Kind)
		assert.Equal(t, "node-1", entry.Event.Node)

		e := entry.Event
		packets := e.Packets.String()
		if packets == "" {
			packets = "0"
		}
		events = append(events, fmt.Sprintf("%s %s %s",
			e.Action, e.Cidr, packets))
	}
	f.out.Reset()

	return events
}

func TestFirewallManualBlock(t *testing.T) {
	f := newTestFirewall()
	network := netip.MustParsePrefix("198.51.100.0/24")

	require.NoError(t, f.block(network, time.Minute, "abuse", "admin"))
	assert.Contains(t, f.out.String(), "abuse")
	assert.Equal(t, []string{"blocked 198.51.100.0/24 0"}, f.events(t))

	// logged once per drop, not per sweep
	f.table.blocks[network] = dmztransport.Counter{Packets: 5, Bytes: 300}
	require.NoError(t, f.logDrops())
	require.NoError(t, f.logDrops())
	assert.Equal(t, []string{"dropped 198.51.100.0/24 5"}, f.events(t))

	f.table.blocks[network] = dmztransport.Counter{Packets: 7, Bytes: 420}
	require.NoError(t, f.logDrops())
	assert.Equal(t, []string{"dropped 198.51.100.0/24 2"}, f.events(t))

	f.clock.at = f.clock.at.Add(59 * time.Second)
	require.NoError(t, f.sweep())
	assert.Empty(t, f.events(t))

	f.clock.at = f.clock.at.Add(time.Second)
	require.NoError(t, f.sweep())
	assert.Equal(t, []string{"unblocked 198.51.100.0/24 7"}, f.events(t))
	assert.Empty(t, f.table.blocks)
}

func TestFirewallBlockAgainKeepsCount(t *testing.T) {
	f := newTestFirewall()
	network := netip.MustParsePrefix("198.51.100.2/32")
	require.NoError(t, f.block(network, time.Minute, "", ""))
	f.table.blocks[network] = dmztransport.Counter{Packets: 5}

	// for good now
	require.NoError(t, f.block(network, 0, "again", "admin"))
	f.clock.at = f.clock.at.Add(time.Hour)
	require.NoError(t, f.sweep())

	blocks, err := f.list()
	require.NoError(t, err)
	require.Len(t, blocks, 1)
	assert.Equal(t, "again", blocks[0].reason)
	assert.EqualValues(t, 5, blocks[0].dropped.Packets)
}

// A block of SZ_DATAPLANE_BLOCKLIST lasts as long as the dataplane runs,
// whatever BlockIP asks for, until it is lifted.
func TestFirewallConfiguredBlockLasts(t *testing.T) {
	f := newTestFirewall()
	network := netip.MustParsePrefix("198.51.100.0/24")
	require.NoError(t, f.configure(network, "SZ_DATAPLANE_BLOCKLIST"))
	require.NoError(t, f.block(network, time.Minute, "abuse", "admin"))

	f.clock.at = f.clock.at.Add(time.Hour)
	require.NoError(t, f.sweep())
	assert.Contains(t, f.table.blocks, network)

	blocks, err := f.list()
	require.NoError(t, err)
	require.Len(t, blocks, 1)
	assert.Zero(t, blocks[0].until)

	require.NoError(t, f.unblock(network))
	assert.Empty(t, f.table.blocks)
}

func TestFirewallLogsLastDropsOnStop(t *testing.T) {
	f := newTestFirewall()
	network := netip.MustParsePrefix("198.51.100.2/32")
	require.NoError(t, f.block(network, 0, "", ""))
	f.table.blocks[network] = dmztransport.Counter{Packets: 5}

	f.start()
	f.stop()

	assert.Equal(t, []string{"blocked 198.51.100.2/32 0",
		"dropped 198.51.100.2/32 5"}, f.events(t))
}

func TestFirewallRefusesWideBlocks(t *testing.T) {
	tests := []struct {
		give    string
		wantErr error
	}{
		{"0.0.0.0/0", errWideBlock},
		{"10.0.0.0/7", errWideBlock},
		{"10.0.0.0/8", nil},
		{"::/0", errWideBlock},
		{"2001:db8::/32", nil},
		// IPv4 is ::ffff:0:0/96 in the maps
		{"::/16", errWideBlock},
		{"::/64", errWideBlock},
		{"::/80", errWideBlock},
		{"::/96", nil},
	}

	for _, tt := range tests {
		t.Run(tt.give, func(t *testing.T) {
			err := newTestFirewall().block(
				netip.MustParsePrefix(tt.give), 0, "", "")

			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestFirewallFlood(t *testing.T) {
	f := newTestFirewall()
	source := f.table.ban("198.51.100.2/32", 1, 10, f.clock.at)

	require.NoError(t, f.sweep())
	require.NoError(t, f.sweep())
	assert.Equal(t, []string{"blocked 198.51.100.2/32 10"}, f.events(t))

	// banned again between two sweeps
	f.table.ban("198.51.100.2/32", 7, 3, f.clock.at)
	require.NoError(t, f.sweep())
	assert.Equal(t, []string{"unblocked 198.51.100.2/32 10",
		"blocked 198.51.100.2/32 3"}, f.events(t))

	// it expired
	ban := f.table.bans[source]
	ban.Expired, ban.Dropped.Packets = true, 90
	f.table.bans[source] = ban
	require.NoError(t, f.sweep())
	assert.Equal(t, []string{"unblocked 198.51.100.2/32 90"}, f.events(t))
	assert.Empty(t, f.table.bans)

	// it floods again
	f.table.ban("198.51.100.2/32", 2, 1, f.clock.at)
	require.NoError(t, f.sweep())
	assert.Equal(t, []string{"blocked 198.51.100.2/32 1"}, f.events(t))
}

func TestFirewallUnblock(t *testing.T) {
	f := newTestFirewall()
	f.table.ban("2001:db8:1::/64", 1, 10, f.clock.at)
	network := netip.MustParsePrefix("198.51.100.0/24")
	require.NoError(t, f.block(network, 0, "", ""))

	// an address of the source is enough
	require.NoError(t, f.unblock(netip.MustParsePrefix("2001:db8:1::9/128")))
	require.NoError(t, f.unblock(network))
	assert.Empty(t, f.table.bans)
	assert.Empty(t, f.table.blocks)

	assert.ErrorIs(t, f.unblock(network), errNotBlocked)
}

func TestFirewallBoundsItsLogs(t *testing.T) {
	f := newTestFirewall()
	for i := range 3 * _maxBlockLogs {
		f.table.ban(fmt.Sprintf("198.51.%d.%d/32", i/250, i%250), 1,
			uint64(i+1), f.clock.at)
	}

	require.NoError(t, f.sweep())
	assert.Len(t, f.events(t), _maxBlockLogs)

	require.NoError(t, f.logDrops())
	events := f.events(t)
	assert.Len(t, events, _maxBlockLogs)
	assert.Equal(t, "dropped 198.51.1.49/32 300", events[0]) // the most

	blocks, err := f.list()
	require.NoError(t, err)
	assert.Len(t, blocks, 3*_maxBlockLogs)
}

func TestFirewallFailedBlockIsNotHeld(t *testing.T) {
	f := newTestFirewall()
	f.table.err = errors.New("no space")

	assert.Error(t, f.block(netip.MustParsePrefix("198.51.100.2/32"), 0, "",
		""))
	assert.Empty(t, f.manual)
	assert.Empty(t, f.events(t))
}

func TestOptionsOf(t *testing.T) {
	tests := []struct {
		name string
		give map[settingpb.Sz]string
		want dmztransport.Options
	}{
		{"unset", nil, dmztransport.Options{EdgePort: 443,
			IdleAfter: _idleAfter,
			Flood:     dmztransport.FloodLimits{Ban: time.Minute}}},
		{"set", map[settingpb.Sz]string{
			settingpb.Sz_SZ_DATAPLANE_EDGE_PORT:         "7443",
			settingpb.Sz_SZ_DATAPLANE_FLOOD_PACKETS:     "50000",
			settingpb.Sz_SZ_DATAPLANE_FLOOD_CONNECTIONS: "500",
			settingpb.Sz_SZ_DATAPLANE_FLOOD_BLOCK:       "300",
		}, dmztransport.Options{EdgePort: 7443, IdleAfter: _idleAfter,
			Flood: dmztransport.FloodLimits{Packets: 50000,
				Connections: 500, Ban: 5 * time.Minute}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := optionsOf(confOf(tt.give))

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestOptionsOfRefuses(t *testing.T) {
	for key, value := range map[settingpb.Sz]string{
		settingpb.Sz_SZ_DATAPLANE_EDGE_PORT:         "70000",
		settingpb.Sz_SZ_DATAPLANE_FLOOD_PACKETS:     "-1",
		settingpb.Sz_SZ_DATAPLANE_FLOOD_CONNECTIONS: "many",
		settingpb.Sz_SZ_DATAPLANE_FLOOD_BLOCK:       "0",
	} {
		t.Run(key.String(), func(t *testing.T) {
			_, err := optionsOf(confOf(map[settingpb.Sz]string{key: value}))

			assert.ErrorContains(t, err, key.String())
		})
	}
}

func TestNetworksOf(t *testing.T) {
	key := settingpb.Sz_SZ_DATAPLANE_BLOCKLIST

	got, err := networksOf(confOf(map[settingpb.Sz]string{
		key: "198.51.100.0/24, 203.0.113.2,,2001:db8::/32"}), key)
	require.NoError(t, err)
	assert.Equal(t, []netip.Prefix{
		netip.MustParsePrefix("198.51.100.0/24"),
		netip.MustParsePrefix("203.0.113.2/32"),
		netip.MustParsePrefix("2001:db8::/32"),
	}, got)

	_, err = networksOf(confOf(map[settingpb.Sz]string{key: "shop"}), key)
	assert.ErrorContains(t, err, key.String())
}

func confOf(env map[settingpb.Sz]string) *settingpb.Config {
	conf := &settingpb.Config{Env: map[string]string{}}
	for key, value := range env {
		conf.Env[key.String()] = value
	}

	return conf
}

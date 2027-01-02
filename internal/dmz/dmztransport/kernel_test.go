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

package dmztransport

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/cilium/ebpf"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// These tests run the programs in the kernel (BPF_PROG_TEST_RUN) without
// attaching them, and need root:
//
//	go test -c -o /tmp/transp.test ./internal/dmz/dmztransport
//	sudo /tmp/transp.test -test.v

const (
	_edgePort = 8443
	_xdpDrop  = 1
	_xdpPass  = 2
)

// loaded a Context of the kernel; the test is skipped without the rights.
func loaded(t *testing.T) *Context {
	t.Helper()

	return loadedWith(t, FloodLimits{})
}

func loadedWith(t testing.TB, flood FloodLimits) *Context {
	t.Helper()

	return loadedOf(t, Options{Flood: flood, IdleAfter: time.Minute})
}

func loadedOf(t testing.TB, opts Options) *Context {
	t.Helper()

	opts.EdgePort = _edgePort
	ctx, err := NewContext(opts)
	if errors.Is(err, unix.EPERM) {
		t.Skipf("needs root: %v", err)
	}

	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, ctx.Close()) })

	return ctx
}

// frame an Ethernet frame from src to dst with payload bytes of data.
func frame(src, dst string, proto uint8, payload int) []byte {
	from, to := netip.MustParseAddrPort(src), netip.MustParseAddrPort(dst)

	l4 := make([]byte, 8, 8+payload)
	if proto == TCP {
		l4 = make([]byte, 20, 20+payload)
		l4[12] = 5 << 4
	}

	binary.BigEndian.PutUint16(l4[0:], from.Port())
	binary.BigEndian.PutUint16(l4[2:], to.Port())
	l4 = append(l4, make([]byte, payload)...)

	eth := make([]byte, 14)
	if from.Addr().Is4() {
		binary.BigEndian.PutUint16(eth[12:], unix.ETH_P_IP)
	} else {
		binary.BigEndian.PutUint16(eth[12:], unix.ETH_P_IPV6)
	}

	return slices.Concat(eth,
		ipHeader(from.Addr(), to.Addr(), proto, len(l4)), l4)
}

// ipHeader the IPv4 or IPv6 header of a packet of size bytes after it.
func ipHeader(from, to netip.Addr, proto uint8, size int) []byte {
	if from.Is4() {
		ip := make([]byte, 20)
		ip[0] = 4<<4 | 5
		binary.BigEndian.PutUint16(ip[2:], uint16(len(ip)+size))
		ip[9] = proto
		copy(ip[12:], from.AsSlice())
		copy(ip[16:], to.AsSlice())

		return ip
	}

	ip := make([]byte, 40)
	ip[0] = 6 << 4
	binary.BigEndian.PutUint16(ip[4:], uint16(size))
	ip[6] = proto
	copy(ip[8:], from.AsSlice())
	copy(ip[24:], to.AsSlice())

	return ip
}

func run(t *testing.T, prog *ebpf.Program, data []byte) uint32 {
	t.Helper()

	code, err := prog.Run(&ebpf.RunOptions{Data: data})
	require.NoError(t, err)

	return code
}

func flowsOf(t *testing.T, ctx *Context) map[Flow]Stats {
	t.Helper()

	flows := make(map[Flow]Stats)
	require.NoError(t, ctx.Flows(func(f Flow, s Stats) { flows[f] = s }))

	return flows
}

func TestKernelCountsBothWays(t *testing.T) {
	tests := []struct {
		name       string
		giveClient string
		giveEdge   string
		giveProto  uint8
		wantHeader uint64
	}{
		{"tcp4", "203.0.113.2:51234", "203.0.113.1:8443", TCP, 40},
		{"quic4", "203.0.113.2:51234", "203.0.113.1:8443", UDP, 28},
		{"tcp6", "[2001:db8::2]:51234", "[2001:db8::1]:8443", TCP, 60},
		{"quic6", "[2001:db8::2]:51234", "[2001:db8::1]:8443", UDP, 48},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := frame(tt.giveClient, tt.giveEdge, tt.giveProto, 100)
			out := frame(tt.giveEdge, tt.giveClient, tt.giveProto, 900)
			flow := Flow{Client: netip.MustParseAddrPort(tt.giveClient),
				Proto: tt.giveProto}

			testCounts(t, flow, in, out, tt.wantHeader)
		})
	}
}

// testCounts in, of 100 bytes after header, before and after flow is
// tracked, and out, of 900, twice.
func testCounts(t *testing.T, flow Flow, in, out []byte, header uint64) {
	t.Helper()

	ctx := loaded(t)

	// before the edge tells of it
	run(t, ctx.obj.SzIngress, in)

	before, err := ctx.Track(flow)
	require.NoError(t, err)
	assert.Equal(t, Stats{BytesIn: header + 100, PacketsIn: 1}, before)

	run(t, ctx.obj.SzIngress, in)
	run(t, ctx.obj.SzEgress, out)
	run(t, ctx.obj.SzEgress, out)

	assert.Equal(t, map[Flow]Stats{flow: {
		BytesIn: header + 100, PacketsIn: 1,
		BytesOut: 2 * (header + 900), PacketsOut: 2,
	}}, flowsOf(t, ctx))

	untracked, err := ctx.Untracked()
	require.NoError(t, err)
	assert.Equal(t, Counter{Packets: 1, Bytes: header + 100}, untracked)

	require.NoError(t, ctx.Untrack(flow))
	assert.Empty(t, flowsOf(t, ctx))
}

// What a Context has of a flow no edge told goes on in the next one.
func TestKernelResumesPending(t *testing.T) {
	const client, edge = "[2001:db8::2]:1000", "[2001:db8::1]:8443"

	flow := Flow{Client: netip.MustParseAddrPort(client), Proto: UDP}
	in := frame(client, edge, UDP, 100)
	size := uint64(len(in) - 14)

	first := loaded(t)
	run(t, first.obj.SzIngress, in)

	second := loaded(t)
	require.NoError(t, first.Pending(func(f Flow, s Stats) {
		assert.Equal(t, flow, f)
		assert.NoError(t, second.Resume(f, s))
	}))

	run(t, second.obj.SzIngress, in)

	untracked, err := second.Untracked()
	require.NoError(t, err)
	assert.Equal(t, Counter{Packets: 2, Bytes: 2 * size}, untracked)

	before, err := second.Track(flow)
	require.NoError(t, err)
	assert.Equal(t, Stats{BytesIn: 2 * size, PacketsIn: 2}, before)
}

// What a flow carried untracked is no one's once it is idle: its address may
// be of another connection.
func TestKernelDropsIdlePending(t *testing.T) {
	const client, edge = "203.0.113.2:51234", "203.0.113.1:8443"
	const idleAfter = 200 * time.Millisecond

	flow := Flow{Client: netip.MustParseAddrPort(client), Proto: UDP}
	in := frame(client, edge, UDP, 100)

	tests := []struct {
		name string
		// giveAgain packets after the idle time
		giveAgain int
		want      Stats
	}{
		{"idle", 0, Stats{}},
		{"of the next connection", 2, Stats{BytesIn: 256, PacketsIn: 2}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := loadedOf(t, Options{IdleAfter: idleAfter})
			run(t, ctx.obj.SzIngress, in)
			time.Sleep(idleAfter)

			for range tt.giveAgain {
				run(t, ctx.obj.SzIngress, in)
			}

			var pending Stats
			require.NoError(t, ctx.Pending(
				func(_ Flow, s Stats) { pending = s }))
			assert.Equal(t, tt.want, pending)

			before, err := ctx.Track(flow)
			require.NoError(t, err)
			assert.Equal(t, tt.want, before)
		})
	}
}

func TestKernelLeavesOutOtherPackets(t *testing.T) {
	const client, edge = "203.0.113.2:51234", "203.0.113.1:8443"

	fragment := frame(client, edge, TCP, 100)
	fragment[14+7] = 1 // its offset

	arp := frame(client, edge, TCP, 100)
	binary.BigEndian.PutUint16(arp[12:], unix.ETH_P_ARP)

	tests := []struct {
		name string
		give []byte
	}{
		{"another port", frame(client, "203.0.113.1:22", TCP, 100)},
		{"icmp", frame(client, edge, unix.IPPROTO_ICMP, 100)},
		{"next fragment", fragment},
		{"arp", arp},
		{"cut short", frame(client, edge, TCP, 0)[:14+20+4]},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := loaded(t)

			run(t, ctx.obj.SzIngress, tt.give)

			untracked, err := ctx.Untracked()
			require.NoError(t, err)
			assert.Zero(t, untracked)
		})
	}
}

// The frames are padded to 60 bytes, which is no traffic.
func TestKernelLeavesOutPadding(t *testing.T) {
	ctx := loaded(t)
	ack := frame("203.0.113.2:51234", "203.0.113.1:8443", TCP, 0)

	run(t, ctx.obj.SzIngress, append(ack, make([]byte, 6)...))

	untracked, err := ctx.Untracked()
	require.NoError(t, err)
	assert.Equal(t, Counter{Packets: 1, Bytes: 40}, untracked)
}

// A client and the edge, over IPv4 and IPv6.
const (
	_client4, _edge4 = "198.51.100.2:51234", "203.0.113.1:8443"
	_client6, _edge6 = "[2001:db8:1::2]:51234", "[2001:db8::1]:8443"
)

// tagged data, a frame, with the VLAN tags of protos, the outer one first.
func tagged(data []byte, protos ...uint16) []byte {
	var tags []byte
	for _, proto := range protos {
		tags = binary.BigEndian.AppendUint16(tags, proto)
		tags = append(tags, 0, 0) // VLAN 0
	}

	return slices.Concat(data[:12], tags, data[12:])
}

// Packets, and the networks blocked and allowed.
var _blockTests = []struct {
	name      string
	giveBlock string
	giveAllow string
	give      []byte
	want      uint32
	wantBytes uint64
}{
	{"ip4", "198.51.100.2/32", "", frame(_client4, _edge4, TCP, 100),
		_xdpDrop, 140},
	{"net4", "198.51.100.0/24", "", frame(_client4, _edge4, UDP, 100),
		_xdpDrop, 128},
	{"other ip4", "198.51.100.3/32", "", frame(_client4, _edge4, TCP, 100),
		_xdpPass, 0},
	{"any port", "198.51.100.2/32", "",
		frame(_client4, "203.0.113.1:22", TCP, 100), _xdpDrop, 140},
	{"ip6", "2001:db8:1::2/128", "", frame(_client6, _edge6, TCP, 100),
		_xdpDrop, 160},
	{"net6", "2001:db8:1::/48", "", frame(_client6, _edge6, UDP, 100),
		_xdpDrop, 148},
	{"other net6", "2001:db8:2::/48", "", frame(_client6, _edge6, TCP, 100),
		_xdpPass, 0},
	{"allowed", "198.51.100.0/24", "198.51.100.2/32",
		frame(_client4, _edge4, TCP, 100), _xdpPass, 0},
	{"vlan ip4", "198.51.100.2/32", "", tagged(
		frame(_client4, _edge4, TCP, 100), unix.ETH_P_8021Q),
		_xdpDrop, 140},
	{"two vlans ip6", "2001:db8:1::/48", "", tagged(
		frame(_client6, _edge6, UDP, 100), unix.ETH_P_8021AD,
		unix.ETH_P_8021Q), _xdpDrop, 148},
	{"vlan of another ip4", "198.51.100.3/32", "", tagged(
		frame(_client4, _edge4, TCP, 100), unix.ETH_P_8021Q), _xdpPass, 0},
	{"vlan cut short", "198.51.100.2/32", "", tagged(
		frame(_client4, _edge4, TCP, 100), unix.ETH_P_8021Q)[:16],
		_xdpPass, 0},
	{"ip4 is not of ipv6", "::/96", "", frame(_client4, _edge4, TCP, 100),
		_xdpPass, 0},
}

// An IPv6 network that has the IPv4 addresses too would drop all of IPv4.
func TestKernelRefusesIPv6OverIPv4(t *testing.T) {
	ctx := loaded(t)
	network := netip.MustParsePrefix("::/64")

	assert.ErrorIs(t, ctx.Block(network), errCoversIPv4)
	assert.ErrorIs(t, ctx.Allow(network), errCoversIPv4)
	assert.EqualValues(t, _xdpPass,
		run(t, ctx.obj.SzMain, frame(_client4, _edge4, TCP, 100)))
}

func TestKernelDropsBlocked(t *testing.T) {
	for _, tt := range _blockTests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := loaded(t)
			network := netip.MustParsePrefix(tt.giveBlock)
			require.NoError(t, ctx.Block(network))
			if tt.giveAllow != "" {
				require.NoError(t,
					ctx.Allow(netip.MustParsePrefix(tt.giveAllow)))
			}

			assert.Equal(t, tt.want, run(t, ctx.obj.SzMain, tt.give))

			var want Counter
			if tt.want == _xdpDrop {
				want = Counter{Packets: 1, Bytes: tt.wantBytes}
			}
			testDropped(t, ctx, network, want)

			dropped, err := ctx.Unblock(network)
			require.NoError(t, err)
			assert.Equal(t, want, dropped)
			assert.EqualValues(t, _xdpPass,
				run(t, ctx.obj.SzMain, tt.give))
		})
	}
}

// testDropped what was dropped, all of it of network.
func testDropped(t *testing.T, ctx *Context, network netip.Prefix,
	want Counter) {
	t.Helper()

	dropped, err := ctx.Dropped()
	require.NoError(t, err)
	assert.Equal(t, want, dropped)

	blocks := map[netip.Prefix]Counter{}
	require.NoError(t, ctx.Blocks(func(p netip.Prefix, c Counter) {
		blocks[p] = c
	}))
	assert.Equal(t, map[netip.Prefix]Counter{network: want}, blocks)
}

// opening the first packet of a connection: a SYN, or a QUIC Initial.
func opening(src, dst string, proto uint8) []byte {
	data := frame(src, dst, proto, 100)
	l4 := data[len(data)-100:]
	if proto == UDP {
		l4[0] = 0xc3
	} else {
		data[len(data)-100-20+13] = 0x02
	}

	return data
}

// quicPacket a packet of QUIC that begins with first, of version.
func quicPacket(first byte, version uint32) []byte {
	data := frame(_client4, _edge4, UDP, 100)
	payload := data[len(data)-100:]
	payload[0] = first
	binary.BigEndian.PutUint32(payload[1:], version)

	return data
}

// Limits, and the packet sent 3 times, then again.
var _floodTests = []struct {
	name       string
	giveLimits FloodLimits
	give       []byte
	wantCause  BanCause // 0: none
	wantSource string
}{
	{"packets", FloodLimits{Packets: 3}, frame(_client4, _edge4, TCP, 1),
		BanPackets, "198.51.100.2/32"},
	{"syn", FloodLimits{Connections: 3}, opening(_client4, _edge4, TCP),
		BanConnections, "198.51.100.2/32"},
	{"quic initial", FloodLimits{Connections: 3},
		opening(_client6, _edge6, UDP), BanConnections, "2001:db8:1::/64"},
	{"quic v1 initial", FloodLimits{Connections: 3}, quicPacket(0xc3, 1),
		BanConnections, "198.51.100.2/32"},
	{"quic v2 initial", FloodLimits{Connections: 3},
		quicPacket(0xd3, 0x6b3343cf), BanConnections, "198.51.100.2/32"},
	{"quic v1 0-rtt", FloodLimits{Connections: 3}, quicPacket(0xd3, 1),
		0, ""},
	{"quic v2 retry", FloodLimits{Connections: 3},
		quicPacket(0xc3, 0x6b3343cf), 0, ""},
	{"vlan syn", FloodLimits{Connections: 3}, tagged(
		opening(_client4, _edge4, TCP), unix.ETH_P_8021Q),
		BanConnections, "198.51.100.2/32"},
	{"packets of connections", FloodLimits{Connections: 3},
		frame(_client4, _edge4, TCP, 1), 0, ""},
	{"answers of an upstream", FloodLimits{Packets: 3},
		frame("198.51.100.2:443", "203.0.113.1:51234", TCP, 1), 0, ""},
	{"no limit", FloodLimits{}, opening(_client4, _edge4, TCP), 0, ""},
}

func TestKernelBansFloods(t *testing.T) {
	for _, tt := range _floodTests {
		t.Run(tt.name, func(t *testing.T) {
			tt.giveLimits.Ban = time.Minute
			ctx := loadedWith(t, tt.giveLimits)

			for range 3 {
				assert.EqualValues(t, _xdpPass,
					run(t, ctx.obj.SzMain, tt.give))
			}

			if tt.wantCause == 0 {
				assert.EqualValues(t, _xdpPass,
					run(t, ctx.obj.SzMain, tt.give))
				assert.Empty(t, bansOf(t, ctx))

				return
			}

			testBan(t, ctx, tt.give, tt.wantCause,
				netip.MustParsePrefix(tt.wantSource))
		})
	}
}

// testBan the next packets, data, are dropped for cause until the source is
// unbanned.
func testBan(t *testing.T, ctx *Context, data []byte, cause BanCause,
	source netip.Prefix) {
	t.Helper()

	for range 2 {
		assert.EqualValues(t, _xdpDrop, run(t, ctx.obj.SzMain, data))
	}

	bans := bansOf(t, ctx)
	require.Len(t, bans, 1)
	ban := bans[0]
	assert.Equal(t, source, ban.Source)
	assert.Equal(t, cause, ban.Cause)
	assert.EqualValues(t, 2, ban.Dropped.Packets)
	assert.False(t, ban.Expired)
	assert.WithinDuration(t, time.Now(), ban.Since, 5*time.Second)
	assert.Equal(t, time.Minute, ban.Until.Sub(ban.Since))

	dropped, err := ctx.Unban(source)
	require.NoError(t, err)
	assert.Equal(t, ban.Dropped, dropped)
	assert.Empty(t, bansOf(t, ctx))
}

func bansOf(t *testing.T, ctx *Context) []Ban {
	t.Helper()

	var bans []Ban
	require.NoError(t, ctx.Bans(func(b Ban) { bans = append(bans, b) }))

	return bans
}

func TestKernelBanExpires(t *testing.T) {
	ctx := loadedWith(t, FloodLimits{Packets: 1, Ban: 1200 * time.Millisecond})
	data := frame("198.51.100.2:51234", "203.0.113.1:8443", TCP, 1)

	run(t, ctx.obj.SzMain, data)
	assert.EqualValues(t, _xdpDrop, run(t, ctx.obj.SzMain, data))

	time.Sleep(1300 * time.Millisecond)

	assert.True(t, bansOf(t, ctx)[0].Expired)
	assert.EqualValues(t, _xdpPass, run(t, ctx.obj.SzMain, data))
}

func TestKernelNeverBansAllowed(t *testing.T) {
	ctx := loadedWith(t, FloodLimits{Packets: 1, Ban: time.Minute})
	require.NoError(t, ctx.Allow(netip.MustParsePrefix("198.51.100.0/24")))

	data := frame("198.51.100.2:51234", "203.0.113.1:8443", TCP, 1)
	for range 5 {
		assert.EqualValues(t, _xdpPass, run(t, ctx.obj.SzMain, data))
	}
}

// The segments are merged by the kernel on their way (GSO): what is counted
// is what the TCP stack says it sent and received.
func TestKernelMeasuresMergedSegments(t *testing.T) {
	const payload = 8 << 20

	ctx := loaded(t)

	lo, err := net.InterfaceByName("lo")
	require.NoError(t, err)
	require.NoError(t, ctx.Attach(lo.Index))

	edge, client := connected(t)
	flow := Flow{Client: client.LocalAddr().(*net.TCPAddr).AddrPort(),
		Proto: TCP}

	// the handshake is counted already
	before, err := ctx.Track(flow)
	require.NoError(t, err)
	assert.NotZero(t, before.BytesIn)
	assert.NotZero(t, before.BytesOut)

	go func() { _, _ = edge.Write(make([]byte, payload)) }()
	_, err = io.CopyN(io.Discard, client, payload)
	require.NoError(t, err)

	got, err := ctx.Lookup(flow)
	require.NoError(t, err)
	info := infoOf(t, edge)
	t.Logf("counted %+v before %+v, tcp sent %d bytes in %d segments, "+
		"received %d segments", got, before, info.Bytes_sent,
		info.Segs_out, info.Segs_in)

	// IPv4, TCP and its timestamps
	const headers = 20 + 20 + 12
	assert.InDelta(t, info.Segs_out, got.PacketsOut, 5)
	assert.InDelta(t, info.Segs_in, got.PacketsIn, 5)
	assert.Greater(t, got.PacketsOut, uint64(payload/_maxSegment))
	assert.InDelta(t, info.Bytes_sent+headers*uint64(info.Segs_out),
		got.BytesOut, 5*headers)
}

// _maxSegment the most bytes of a segment, those of an Ethernet network.
const _maxSegment = 1448

// connected both ends of a TCP connection to _edgePort.
func connected(t *testing.T) (*net.TCPConn, *net.TCPConn) {
	t.Helper()

	segment := func(_, _ string, c syscall.RawConn) error {
		var err error
		ctrl := c.Control(func(fd uintptr) {
			err = unix.SetsockoptInt(int(fd), unix.IPPROTO_TCP,
				unix.TCP_MAXSEG, _maxSegment+12)
		})

		return errors.Join(ctrl, err)
	}

	lis, err := (&net.ListenConfig{Control: segment}).Listen(
		t.Context(), "tcp4", "127.0.0.1:8443")
	require.NoError(t, err)
	t.Cleanup(func() { _ = lis.Close() })

	client, err := (&net.Dialer{Control: segment}).Dial(
		"tcp4", lis.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	edge, err := lis.Accept()
	require.NoError(t, err)
	t.Cleanup(func() { _ = edge.Close() })

	return edge.(*net.TCPConn), client.(*net.TCPConn)
}

func infoOf(t *testing.T, conn *net.TCPConn) *unix.TCPInfo {
	t.Helper()

	raw, err := conn.SyscallConn()
	require.NoError(t, err)

	var info *unix.TCPInfo
	ctrl := raw.Control(func(fd uintptr) {
		info, err = unix.GetsockoptTCPInfo(int(fd), unix.IPPROTO_TCP,
			unix.TCP_INFO)
	})
	require.NoError(t, errors.Join(ctrl, err))

	return info
}

// BenchmarkKernelFirewall the time sz_main takes per packet.
//
//	sudo /tmp/transp.test -test.run '^$' -test.bench Kernel
func BenchmarkKernelFirewall(b *testing.B) {
	data := frame("198.51.100.2:51234", "203.0.113.1:8443", TCP, 0)
	limits := FloodLimits{Packets: 1 << 31, Ban: time.Minute}

	for _, bb := range []struct {
		name       string
		giveLimits FloodLimits
		giveBlock  string
	}{
		{"passed", FloodLimits{}, "192.0.2.0/24"},
		{"passed with limits", limits, "192.0.2.0/24"},
		{"blocked", FloodLimits{}, "198.51.100.0/24"},
		{"banned", FloodLimits{Packets: 1, Ban: time.Hour}, "192.0.2.0/24"},
	} {
		b.Run(bb.name, func(b *testing.B) {
			ctx := loadedWith(b, bb.giveLimits)
			require.NoError(b, ctx.Block(netip.MustParsePrefix(bb.giveBlock)))

			_, perPacket, err := ctx.obj.SzMain.Benchmark(
				data, 1_000_000, nil)
			require.NoError(b, err)
			b.ReportMetric(float64(perPacket.Nanoseconds()), "ns/packet")
		})
	}
}

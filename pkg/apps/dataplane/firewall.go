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
	"cmp"
	"context"
	"errors"
	"iter"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sentinez/common/szlog"
	transportpb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/transport/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmztransport"
)

// _maxBlockLogs the most floods logged one by one between two logDrops, and
// the most blocks in one: a flood comes from thousands of sources, and must
// not flood the logs too.
const _maxBlockLogs = 100

// _sweepPeriod how often the blocks are looked at: as short as the shortest
// one.
const _sweepPeriod = time.Second

// The widest networks to block: a mistake does not cut everyone off. Nor does
// an IPv6 one that covers IPv4 (dmztransport.CoversIPv4).
const (
	_minBlockBits4 = 8
	_minBlockBits6 = 16
)

// The BlockEvent.action.
const (
	_actionBlocked   = "blocked"
	_actionDropped   = "dropped"
	_actionUnblocked = "unblocked"
)

// _causePrefix of the names of the BlockCause, which BlockEvent.cause leaves
// out.
const _causePrefix = "BLOCK_CAUSE_"

var (
	errWideBlock  = errors.New("network too wide to block")
	errNotBlocked = errors.New("not blocked")
)

// blockTable drops the packets: a dmztransport.Context. Unblock and Unban
// return what was dropped, none when the network was not blocked.
type blockTable interface {
	Block(network netip.Prefix) error
	Unblock(network netip.Prefix) (dmztransport.Counter, error)
	Blocks(visit func(netip.Prefix, dmztransport.Counter)) error
	Bans(visit func(dmztransport.Ban)) error
	Unban(source netip.Prefix) (dmztransport.Counter, error)
}

var _ blockTable = (*dmztransport.Context)(nil)

// block is a network whose packets are dropped.
type block struct {
	network netip.Prefix
	cause   transportpb.BlockCause
	// reason and by of a manual one
	reason, by string
	since      time.Time
	until      time.Time // zero: until it is lifted
	dropped    dmztransport.Counter

	// logged what of dropped is in a dropped event
	logged dmztransport.Counter
	// silent one of too many to log
	silent bool
	// configured one of SZ_DATAPLANE_BLOCKLIST
	configured bool
	// banId the dmztransport.Ban.Id of a flood
	banId uint64
}

// firewall holds the blocks of a table: the manual ones, which it ends, and
// those the programs decide on a flood. It logs what happens to them.
type firewall struct {
	table blockTable
	now   func() time.Time
	log   szlog.Log
	node  string

	mu     sync.Mutex
	manual map[netip.Prefix]*block
	floods map[netip.Prefix]*block
	// fresh the floods since the last logDrops
	fresh int

	cancel context.CancelFunc
	done   chan struct{}
}

func newFirewall(table blockTable, now func() time.Time, log szlog.Log,
	node string) *firewall {
	return &firewall{
		table:  table,
		now:    now,
		log:    log,
		node:   node,
		manual: make(map[netip.Prefix]*block),
		floods: make(map[netip.Prefix]*block),
	}
}

// start sweeps the blocks and logs the drops until stop.
func (f *firewall) start() {
	ctx, cancel := context.WithCancel(context.Background())
	f.cancel, f.done = cancel, make(chan struct{})

	go f.run(ctx)
}

// stop logs the last drops, then ends.
func (f *firewall) stop() {
	f.cancel()
	<-f.done
}

func (f *firewall) run(ctx context.Context) {
	defer close(f.done)

	sweep := time.NewTicker(_sweepPeriod)
	defer sweep.Stop()

	drops := time.NewTicker(_lossPeriod)
	defer drops.Stop()

	for {
		var err error

		select {
		case <-sweep.C:
			err = f.sweep()
		case <-drops.C:
			err = f.logDrops()
		case <-ctx.Done():
			err = f.logDrops()
		}

		if err != nil {
			szlog.Errorf("dataplane: firewall: %v", err)
		}

		if ctx.Err() != nil {
			return
		}
	}
}

// configure drops the packets of network, of the setting by, as long as the
// dataplane runs: block does not shorten it, only unblock lifts it.
func (f *firewall) configure(network netip.Prefix, by string) error {
	if err := f.block(network, 0, "", by); err != nil {
		return err
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	f.manual[network].configured = true

	return nil
}

// block drops the packets of network for ttl, or until unblock when 0.
// Blocked already, it takes the new ttl, reason and by, but no ttl when it is
// a configured one.
func (f *firewall) block(network netip.Prefix, ttl time.Duration,
	reason, by string) error {
	least := _minBlockBits6
	if network.Addr().Is4() {
		least = _minBlockBits4
	}

	if network.Bits() < least || dmztransport.CoversIPv4(network) {
		return errWideBlock
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	b, ok := f.manual[network]
	if !ok {
		if err := f.table.Block(network); err != nil {
			return err
		}

		b = &block{
			network: network, since: f.now(),
			cause: transportpb.BlockCause_BLOCK_CAUSE_MANUAL,
		}
		f.manual[network] = b
	}

	b.reason, b.by, b.until = reason, by, time.Time{}
	if ttl > 0 && !b.configured {
		b.until = f.now().Add(ttl)
	}

	f.logBlock(_actionBlocked, b, b.dropped)

	return nil
}

// unblock lifts the block of network, or else the one of a flood from it.
func (f *firewall) unblock(network netip.Prefix) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if b, ok := f.manual[network]; ok {
		return f.lift(b)
	}

	// it may be of a flood that just began
	if err := f.refreshFloods(); err != nil {
		return err
	}

	if network.IsSingleIP() {
		network = dmztransport.SourceOf(network.Addr())
	}

	if b, ok := f.floods[network]; ok {
		return f.lift(b)
	}

	return errNotBlocked
}

// list the blocks, the latest first.
func (f *firewall) list() ([]block, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if err := f.refresh(); err != nil {
		return nil, err
	}

	blocks := make([]block, 0, len(f.manual)+len(f.floods))
	for b := range f.all() {
		blocks = append(blocks, *b)
	}

	slices.SortFunc(blocks, func(a, b block) int {
		return cmp.Or(b.since.Compare(a.since),
			a.network.Compare(b.network))
	})

	return blocks, nil
}

// all the blocks, manual and of floods; f.mu is held.
func (f *firewall) all() iter.Seq[*block] {
	return func(yield func(*block) bool) {
		for _, held := range []map[netip.Prefix]*block{f.manual, f.floods} {
			for _, b := range held {
				if !yield(b) {
					return
				}
			}
		}
	}
}

// sweep ends the manual blocks past their time, and logs the floods that
// began and ended.
func (f *firewall) sweep() error {
	f.mu.Lock()
	defer f.mu.Unlock()

	errs := []error{f.refreshFloods()}

	for _, b := range f.manual {
		if !b.until.IsZero() && !f.now().Before(b.until) {
			errs = append(errs, f.lift(b))
		}
	}

	return errors.Join(errs...)
}

// lift ends b, a block of f.
func (f *firewall) lift(b *block) error {
	held, lift := f.manual, f.table.Unblock
	if b.banId != 0 {
		held, lift = f.floods, f.table.Unban
	}

	dropped, err := lift(b.network)
	if err != nil {
		return err
	}

	// none when the kernel made room of it for others
	if dropped.Packets > b.dropped.Packets {
		b.dropped = dropped
	}

	delete(held, b.network)
	f.logBlock(_actionUnblocked, b, b.dropped)

	return nil
}

// refresh reads what the manual blocks dropped, and the floods of the table.
func (f *firewall) refresh() error {
	err := f.table.Blocks(func(network netip.Prefix,
		dropped dmztransport.Counter) {
		if b, ok := f.manual[network]; ok {
			b.dropped = dropped
		}
	})

	return errors.Join(err, f.refreshFloods())
}

// refreshFloods reads the floods of the table: those that began, and ended.
func (f *firewall) refreshFloods() error {
	bans := make(map[netip.Prefix]dmztransport.Ban)
	err := f.table.Bans(func(ban dmztransport.Ban) {
		bans[ban.Source] = ban
	})
	if err != nil {
		return err
	}

	f.addFloods(bans)

	return f.endFloods(bans)
}

// _floodCauses the BlockCause of a dmztransport.BanCause.
var _floodCauses = map[dmztransport.BanCause]transportpb.BlockCause{
	dmztransport.BanPackets: transportpb.
		BlockCause_BLOCK_CAUSE_PACKETS,
	dmztransport.BanConnections: transportpb.
		BlockCause_BLOCK_CAUSE_CONNECTIONS,
}

// addFloods holds the bans, and logs the new ones.
func (f *firewall) addFloods(bans map[netip.Prefix]dmztransport.Ban) {
	for source, ban := range bans {
		b, ok := f.floods[source]
		if ok && b.banId != ban.Id {
			// it expired, and the source was banned again since
			f.logBlock(_actionUnblocked, b, b.dropped)
			ok = false
		}

		if !ok {
			f.fresh++
			b = &block{
				network: source, cause: _floodCauses[ban.Cause],
				since: ban.Since, until: ban.Until,
				banId: ban.Id, silent: f.fresh > _maxBlockLogs,
			}
			f.floods[source] = b
			f.logBlock(_actionBlocked, b, ban.Dropped)
		}

		b.dropped = ban.Dropped
	}
}

// endFloods lifts the bans that expired, and forgets those the kernel made
// room of for others.
func (f *firewall) endFloods(
	bans map[netip.Prefix]dmztransport.Ban) error {
	var errs []error
	for source, b := range f.floods {
		if ban, ok := bans[source]; !ok || ban.Expired {
			errs = append(errs, f.lift(b))
		}
	}

	return errors.Join(errs...)
}

// logDrops logs the blocks that dropped packets since the last time, those
// that dropped the most when there are too many, and the number of the floods
// that were not logged.
func (f *firewall) logDrops() error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if err := f.refresh(); err != nil {
		return err
	}

	if f.fresh > _maxBlockLogs {
		szlog.Warnf("dataplane: %d more sources blocked for a flood",
			f.fresh-_maxBlockLogs)
	}

	f.fresh = 0

	active := f.active()
	slices.SortFunc(active, func(a, b *block) int {
		return cmp.Compare(b.unlogged().Packets, a.unlogged().Packets)
	})

	for i, b := range active {
		if i < _maxBlockLogs {
			// it may be one whose blocked event was left out
			b.silent = false
			f.logBlock(_actionDropped, b, b.unlogged())
		}

		b.logged = b.dropped
	}

	return nil
}

// active the blocks that dropped packets since the last dropped event.
func (f *firewall) active() []*block {
	var active []*block
	for b := range f.all() {
		if b.dropped != b.logged {
			active = append(active, b)
		}
	}

	return active
}

// unlogged what was dropped since the last dropped event.
func (b *block) unlogged() dmztransport.Counter {
	return dmztransport.Counter{
		Packets: b.dropped.Packets - b.logged.Packets,
		Bytes:   b.dropped.Bytes - b.logged.Bytes,
	}
}

func (f *firewall) logBlock(action string, b *block,
	dropped dmztransport.Counter) {
	if b.silent {
		return
	}

	f.log.Info("network: ip block", &transportpb.BlockEvent{
		Action: action,
		Cause: strings.ToLower(
			strings.TrimPrefix(b.cause.String(), _causePrefix)),
		Cidr:    b.network.String(),
		Reason:  b.reason,
		By:      b.by,
		Node:    f.node,
		Packets: int64(dropped.Packets),
		Bytes:   int64(dropped.Bytes),
		Since:   b.since.UnixMilli(),
		Until:   millis(b.until),
	})
}

// millis t in milliseconds, 0 for none.
func millis(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}

	return t.UnixMilli()
}

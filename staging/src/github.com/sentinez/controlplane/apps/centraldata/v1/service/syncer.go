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

package centraldatasvc

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/sentinez/common/szcodec/protobuf"
	"github.com/sentinez/common/szcolor"
	"github.com/sentinez/common/szerror"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szstorage/dbx"
	centraldatarepos "github.com/sentinez/controlplane/apps/centraldata/v1/repos"
	"github.com/sentinez/controlplane/pkg/rowsize"
	centraldatapb "github.com/sentinez/sentinez/api/proto/sentinez/apps/centraldata/v1"
	"google.golang.org/protobuf/proto"
)

const (
	// DefaultReconcile how often the tables are compared with the memory,
	// to catch the notifications postgres dropped.
	DefaultReconcile = time.Minute
	_retryStart      = time.Second
	_retryMax        = 30 * time.Second
)

// Publisher sends the changes to the edges.
type Publisher interface {
	Publish(ctx context.Context, change *centraldatapb.Change) error
}

// Syncer keeps the memory equal to the synced tables of the database, and
// publishes every change it applies.
type Syncer struct {
	memory    centraldatarepos.Memory
	tables    []centraldatarepos.Table
	listen    func(context.Context) (centraldatarepos.Subscription, error)
	publisher Publisher
	reconcile time.Duration

	// mu orders a write to the memory with its publication, so the
	// versions reach the edges in order.
	mu     sync.Mutex
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewSyncer returns a Syncer of tables. listen opens a subscription to the
// notifications of the tables; reconcile is the period of the comparison
// with the database ([DefaultReconcile] when 0).
func NewSyncer(memory centraldatarepos.Memory, tables []centraldatarepos.Table,
	listen func(context.Context) (centraldatarepos.Subscription, error),
	publisher Publisher, reconcile time.Duration) *Syncer {

	if reconcile <= 0 {
		reconcile = DefaultReconcile
	}

	return &Syncer{
		memory:    memory,
		tables:    tables,
		listen:    listen,
		publisher: publisher,
		reconcile: reconcile,
	}
}

// Start listens first, then loads the tables, so nothing that changes
// while loading is missed; it returns once the memory holds them, and keeps
// them up to date until Close.
func (s *Syncer) Start(ctx context.Context) error {
	sub, err := s.listen(ctx)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}

	if err := s.sync(ctx, false /* publish */); err != nil {
		_ = sub.Close(ctx)

		return err
	}

	runCtx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel

	s.wg.Add(2)
	go s.listenLoop(runCtx, sub)
	go s.reconcileLoop(runCtx)

	return nil
}

// Close stops the loops and waits for them.
func (s *Syncer) Close() {
	if s.cancel != nil {
		s.cancel()
	}

	s.wg.Wait()
}

func (s *Syncer) listenLoop(ctx context.Context,
	sub centraldatarepos.Subscription) {
	defer s.wg.Done()
	defer func() { _ = sub.Close(context.Background()) }()

	for ctx.Err() == nil {
		change, err := sub.Next(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}

			szlog.Warnf("centraldata: listen: %v", err)
			sub = s.reconnect(ctx, sub)

			continue
		}

		s.handle(ctx, change)
	}
}

// reconnect replaces the lost subscription, retrying with backoff until
// ctx ends, and starts a new epoch: the changes of the gap are unknown, so
// the edges must load the tables again.
func (s *Syncer) reconnect(ctx context.Context,
	lost centraldatarepos.Subscription) centraldatarepos.Subscription {

	_ = lost.Close(context.Background())

	for wait := _retryStart; ctx.Err() == nil; wait = min(wait*2, _retryMax) {
		sub, err := s.listen(ctx)
		if err == nil {
			if err = s.resync(ctx); err == nil {
				return sub
			}

			_ = sub.Close(context.Background())
		}

		szlog.Warnf("centraldata: reconnect: %v", err)
		sleep(ctx, wait)
	}

	return closedSubscription{}
}

func (s *Syncer) resync(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	epoch := s.memory.Reset()
	if err := s.syncLocked(ctx, false /* publish */); err != nil {
		return err
	}

	s.publish(ctx, &centraldatapb.Change{
		Version: s.memory.Version(),
		Epoch:   epoch,
	})

	return nil
}

func (s *Syncer) reconcileLoop(ctx context.Context) {
	defer s.wg.Done()

	ticker := time.NewTicker(s.reconcile)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.sync(ctx, true /* publish */); err != nil {
				szlog.Warnf("centraldata: reconcile: %v", err)
			}
		}
	}
}

// sync makes the memory equal to the database, publishing what changed
// when publish.
func (s *Syncer) sync(ctx context.Context, publish bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.syncLocked(ctx, publish)
}

// syncLocked logs its progress table by table: every table when it loads
// them (publish false), only those that changed when it reconciles.
func (s *Syncer) syncLocked(ctx context.Context, publish bool) error {
	for i, table := range s.tables {
		begin := time.Now()

		rows, err := table.List(ctx)
		if err != nil {
			return err
		}

		upserted, deleted, err := s.diff(ctx, table, rows, publish)
		if err != nil {
			return err
		}

		tableSync{
			table: table.Name(), index: i + 1, total: len(s.tables),
			rows: len(rows), upserted: upserted, deleted: deleted,
			took: time.Since(begin),
		}.log(publish)
	}

	return nil
}

// diff upserts the rows the memory lacks or holds different, and deletes
// those the database no longer has, or has too large (fits); it returns how
// many of each.
func (s *Syncer) diff(ctx context.Context, table centraldatarepos.Table,
	rows []proto.Message, publish bool) (int, int, error) {

	held, err := s.held(table.Name())
	if err != nil {
		return 0, 0, err
	}

	changed := changedRows(table.Name(), rows, held)
	if err := s.upsert(ctx, table.Name(), changed, publish); err != nil {
		return 0, 0, err
	}

	for id, old := range held {
		debugDiff(table.Name(), id, old, nil)

		if err := s.remove(ctx, table.Name(), id, publish); err != nil {
			return 0, 0, err
		}
	}

	return len(changed), len(held), nil
}

// changedRows the rows that fit and that held, by id, lacks or has different.
// It takes the rows kept out of held, which then has the ones to delete.
func changedRows(table dbx.Table, rows []proto.Message,
	held map[string]proto.Message) []proto.Message {
	var changed []proto.Message
	for _, row := range rows {
		id := idOf(row)
		old, ok := held[id]
		same := ok && proto.Equal(old, row)

		// what the memory holds fits; else it stays in held, to delete
		if !same && !fits(table, row) {
			continue
		}
		delete(held, id)

		if !same {
			debugDiff(table, id, old, row)

			changed = append(changed, row)
		}
	}

	return changed
}

// tableSync what the sync of a table read and changed in the memory.
type tableSync struct {
	table             dbx.Table
	index, total      int
	rows              int
	upserted, deleted int
	took              time.Duration
}

// log the progress of a load (publish false), or of a reconcile when it
// changed something: a reconcile that finds nothing stays quiet.
func (t tableSync) log(publish bool) {
	if !publish {
		szlog.Infof("centraldata: load %s %d/%d: %d rows, "+
			"%d upserted, %d deleted in %s", t.table, t.index, t.total,
			t.rows, t.upserted, t.deleted, t.took)

		return
	}

	if t.upserted+t.deleted > 0 {
		szlog.Infof("centraldata: reconcile %s: %d upserted, "+
			"%d deleted in %s", t.table, t.upserted, t.deleted, t.took)
	}
}

// debugDiff logs a row that differs from the memory (old is nil when the row
// is new, row is nil when it was deleted), as a colored line diff like git's.
func debugDiff(table dbx.Table, id string, old, row proto.Message) {
	szlog.Debugf("centraldata: diff %v",
		rowDiff{table: table, id: id, old: old, row: row})
}

// held the rows of the memory by id.
func (s *Syncer) held(table dbx.Table) (map[string]proto.Message, error) {
	held := make(map[string]proto.Message)

	_, _, err := s.memory.Snapshot([]dbx.Table{table},
		func(_ dbx.Table, row any) error {
			msg, ok := row.(proto.Message)
			if !ok {
				return fmt.Errorf("%s holds %T", table, row)
			}

			held[idOf(msg)] = msg

			return nil
		})

	return held, err
}

// handle applies a notification: the row is read again, as it may have
// changed since.
func (s *Syncer) handle(ctx context.Context, change centraldatarepos.Change) {
	table, ok := s.table(change.Table)
	if !ok {
		return
	}

	szlog.Debugf("centraldata: trigger %s %s %s",
		change.Op, change.Table, change.Id)

	s.mu.Lock()
	defer s.mu.Unlock()

	row, err := table.Get(ctx, change.Id)
	switch {
	case szerror.IsNotFound(err):
		s.debugChange(table.Name(), change.Id, nil)
		err = s.remove(ctx, table.Name(), change.Id, true /* publish */)
	case err == nil && !fits(table.Name(), row):
		err = s.remove(ctx, table.Name(), change.Id, true /* publish */)
	case err == nil:
		s.debugChange(table.Name(), change.Id, row)
		err = s.upsert(ctx, table.Name(), []proto.Message{row},
			true /* publish */)
	}

	if err != nil {
		szlog.Errorf("centraldata: apply %s %s: %v",
			table.Name(), change.Id, err)
	}
}

// fits reports whether row may be sent to the edges, and logs an error when
// it is too large (rowsize.MaxSynced): the edges then go on as if it was
// deleted, also when they had an older version of it. Sent, it would end the
// sync of every tenant.
func fits(table dbx.Table, row proto.Message) bool {
	if rowsize.Synced(row) {
		return true
	}

	szlog.Errorf("centraldata: %s %s is left out, the edges do not apply "+
		"it: %d bytes, %d at most", table, idOf(row), proto.Size(row),
		rowsize.MaxSynced)

	return false
}

// debugChange logs the row held by the memory against the one the database
// has now (nil when it was deleted).
func (s *Syncer) debugChange(table dbx.Table, id string,
	row proto.Message) {

	szlog.Debugf("centraldata: diff %v",
		rowDiff{memory: s.memory, table: table, id: id, row: row})
}

// table the synced table of name.
func (s *Syncer) table(
	name dbx.Table) (centraldatarepos.Table, bool) {
	for _, table := range s.tables {
		if table.Name() == name {
			return table, true
		}
	}

	return nil, false
}

// upsert writes rows to the memory: in one write, or one by one when each
// is published with its own version.
func (s *Syncer) upsert(ctx context.Context, table dbx.Table,
	rows []proto.Message, publish bool) error {

	if !publish {
		batch := make([]any, len(rows))
		for i, row := range rows {
			batch[i] = row
		}

		_, err := s.memory.UpsertAt(table, batch...)

		return err
	}

	for _, row := range rows {
		version, err := s.memory.UpsertAt(table, row)
		if err != nil {
			return err
		}

		change, err := upsertChange(table, row)
		if err != nil {
			return err
		}

		change.Version, change.Epoch = version, s.memory.Epoch()
		s.publish(ctx, change)
	}

	return nil
}

// remove deletes the row of id, which the memory may not hold.
func (s *Syncer) remove(ctx context.Context, table dbx.Table,
	id string, publish bool) error {

	version, err := s.memory.DeleteAt(table, id)
	if szerror.IsNotFound(err) {
		return nil
	}

	if err != nil {
		return err
	}

	if publish {
		s.publish(ctx, &centraldatapb.Change{
			Table:   table.String(),
			Op:      centraldatapb.Change_OP_DELETE,
			Id:      id,
			Version: version,
			Epoch:   s.memory.Epoch(),
		})
	}

	return nil
}

// publish never fails the sync: an edge that misses a change sees the gap
// of versions and loads the tables again.
func (s *Syncer) publish(ctx context.Context, change *centraldatapb.Change) {
	if err := s.publisher.Publish(ctx, change); err != nil {
		szlog.Warnf("centraldata: publish %s %s: %v",
			change.GetTable(), change.GetId(), err)
	}
}

// idOf the id of a row of any model.
func idOf(row proto.Message) string {
	if m, ok := row.(interface{ GetId() string }); ok {
		return m.GetId()
	}

	return ""
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()

	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

// rowDiff formats a row against the one the memory holds, old, or the one
// it holds now when memory is set. Nothing is read or formatted until
// String is called, so it costs nothing when the debug level is off.
type rowDiff struct {
	memory   centraldatarepos.Memory
	table    dbx.Table
	id       string
	old, row proto.Message
}

func (d rowDiff) String() string {
	old := d.old
	if d.memory != nil {
		if raw, err := d.memory.Row(d.table, d.id); err == nil {
			old, _ = raw.(proto.Message)
		}
	}

	return szcolor.Yellow.Add(d.table.String()) + " " + d.id + "\n" +
		protobuf.Diff{Old: old, New: d.row}.String()
}

// closedSubscription ends the listen loop once ctx is done.
type closedSubscription struct{}

func (closedSubscription) Next(
	ctx context.Context) (centraldatarepos.Change, error) {
	<-ctx.Done()

	return centraldatarepos.Change{}, ctx.Err()
}

func (closedSubscription) Close(context.Context) error { return nil }

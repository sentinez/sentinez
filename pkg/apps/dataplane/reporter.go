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
	"context"
	"time"

	"github.com/sentinez/pkg/szdef/prefix"
	"github.com/sentinez/pkg/szlog"
	"github.com/sentinez/pkg/szlog/sdklog"
	"github.com/sentinez/pkg/szrand"
	dataplanepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/dataplane/v1"
	transportpb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/transport/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	szstdtransport "github.com/sentinez/sentinez/internal/szstd/transport"
)

const (
	// _period what an event sums the traffic of: the narrowest bucket of
	// the charts.
	_period = 10 * time.Second
	// _lossPeriod how often the traffic of no resource and the packets
	// dropped are logged.
	_lossPeriod = time.Minute
)

// packetCounters the packets out of the events: a szstdtransport.Context.
type packetCounters interface {
	Dropped() (szstdtransport.Counter, error)
	Untracked() (szstdtransport.Counter, error)
}

var _ packetCounters = (*szstdtransport.Context)(nil)

// reporter exports the traffic a meter sums, a transportpb.BandwidthEvent
// per resource, protocol and period.
type reporter struct {
	meter    *meter
	counters packetCounters
	log      szlog.Log
	node     string
	// from the start of the current period
	from time.Time
	// dropped and lost the last ones logged
	dropped, lost uint64

	cancel context.CancelFunc
	done   chan struct{}
}

// startReporter reports the traffic of m until stop.
func startReporter(conf *settingpb.Config, exporter *sdklog.Exporter,
	m *meter, counters packetCounters, node string) *reporter {
	if conf.Get(settingpb.Sz_SZ_KAFKA_URI) == "" {
		szlog.Warnf("dataplane: %s unset, the bandwidth goes to the logs "+
			"only", settingpb.Sz_SZ_KAFKA_URI)
	}

	ctx, cancel := context.WithCancel(context.Background())
	r := &reporter{
		meter:    m,
		counters: counters,
		log: szlog.NewLog(dataplanepb.GetMetaDataplaneServiceKey(),
			typepb.LogType_LOG_TYPE_BANDWIDTH, szlog.LevelInfo,
			exporter.Option()),
		node:   node,
		from:   m.now(),
		cancel: cancel,
		done:   make(chan struct{}),
	}

	go r.run(ctx)

	return r
}

// stop reports the last period, then ends.
func (r *reporter) stop() {
	r.cancel()
	<-r.done
}

func (r *reporter) run(ctx context.Context) {
	defer close(r.done)

	period := time.NewTicker(_period)
	defer period.Stop()

	loss := time.NewTicker(_lossPeriod)
	defer loss.Stop()

	for {
		select {
		case <-period.C:
			r.report()
		case <-loss.C:
			r.logDropped()
			r.logUntracked()
		case <-ctx.Done():
			r.report()
			// what is untracked, the next dataplane goes on with
			r.logDropped()

			return
		}
	}
}

// report exports the traffic of the period that ends now.
func (r *reporter) report() {
	usage, err := r.meter.collect()
	if err != nil {
		szlog.Errorf("dataplane: collect: %v", err)
	}

	// failed, the period goes on
	if usage == nil {
		return
	}

	from := r.from
	r.from = r.meter.now()

	for key, stats := range usage {
		r.log.Info("network: bandwidth", r.eventOf(key, stats, from))
	}
}

func (r *reporter) eventOf(key usageKey, stats szstdtransport.Stats,
	from time.Time) *transportpb.BandwidthEvent {
	return &transportpb.BandwidthEvent{
		Id:         szrand.NewULID(prefix.BandwidthEvent),
		ResourceId: key.resourceId,
		TenantId:   key.tenantId,
		Node:       r.node,
		Protocol:   _protocolNames[key.proto],
		BytesIn:    int64(stats.BytesIn),
		BytesOut:   int64(stats.BytesOut),
		PacketsIn:  int64(stats.PacketsIn),
		PacketsOut: int64(stats.PacketsOut),
		Timestamp:  from.UnixMilli(),
	}
}

// _protocolNames the BandwidthEvent.protocol of the protocol of a flow.
var _protocolNames = map[uint8]string{
	szstdtransport.TCP: "tcp",
	szstdtransport.UDP: "quic",
}

// logDropped logs what the firewall dropped since the last time.
func (r *reporter) logDropped() {
	dropped, err := r.counters.Dropped()
	if err != nil {
		szlog.Errorf("dataplane: %v", err)
		return
	}

	if n := dropped.Bytes - r.dropped; n != 0 {
		szlog.Infof("dataplane: %d bytes dropped by the firewall", n)
	}

	r.dropped = dropped.Bytes
}

// logUntracked logs the traffic of no known resource since the last time.
func (r *reporter) logUntracked() {
	untracked, err := r.counters.Untracked()
	if err != nil {
		szlog.Errorf("dataplane: %v", err)
		return
	}

	// claimed is read last and may be ahead
	lost := untracked.Bytes - min(untracked.Bytes, r.meter.claimedBytes())
	if lost > r.lost {
		szlog.Infof("dataplane: %d bytes of no known resource",
			lost-r.lost)
	}

	r.lost = lost
}

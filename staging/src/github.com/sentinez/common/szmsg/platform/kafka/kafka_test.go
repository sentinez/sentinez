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

package kafka

import (
	"context"
	"crypto/tls"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/sentinez/common/szlog"
	sztopic "github.com/sentinez/common/szmsg/topic"
	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kfake"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"
)

func newCluster(t *testing.T) []string {
	t.Helper()
	cluster, err := kfake.NewCluster(
		kfake.SeedTopics(1, sztopic.EventHTTPSecRule.String()))
	require.NoError(t, err)
	t.Cleanup(cluster.Close)

	return cluster.ListenAddrs()
}

// consumeOne reads the first record of topic.
func consumeOne(t *testing.T, brokers []string,
	topic sztopic.Topic) *kgo.Record {

	t.Helper()
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...),
		kgo.ConsumeTopics(topic.String()))
	require.NoError(t, err)
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	fetches := client.PollRecords(ctx, 1)
	require.NoError(t, fetches.Err())
	records := fetches.Records()
	require.Len(t, records, 1)

	return records[0]
}

func headersOf(r *kgo.Record) map[string]string {
	m := make(map[string]string, len(r.Headers))
	for _, h := range r.Headers {
		m[h.Key] = string(h.Value)
	}

	return m
}

func TestProducerThroughLogger(t *testing.T) {
	brokers := newCluster(t)
	p, err := NewProducer(Config{Brokers: brokers, ServiceName: "edge"})
	require.NoError(t, err)

	want := &secpb.SecRuleEvent{
		Id:                "sr_1",
		MatchedSecruleIds: []string{"a", "b"},
		TenantId:          "tn_1",
		MatchedTime:       1761200000000,
	}
	l := szlog.NewLogCloser("test", typepb.LogType_LOG_TYPE_SECRULE,
		szlog.LevelInfo, szlog.WithEventExporter(p))
	l.Info("secrule: matched", want, io.NopCloser(nil))
	require.NoError(t, p.Shutdown(context.Background()))

	rec := consumeOne(t, brokers, sztopic.EventHTTPSecRule)
	got := &secpb.SecRuleEvent{}
	require.NoError(t, got.UnmarshalVT(rec.Value))
	assert.True(t, proto.Equal(want, got), "got %v", got)
	assert.Equal(t, map[string]string{
		HeaderKind:    "LOG_TYPE_SECRULE",
		HeaderLevel:   "info",
		HeaderMessage: "secrule: matched",
		HeaderService: "edge",
	}, headersOf(rec))
	assert.Zero(t, p.Dropped())
}

func TestProducerDropsUnmappedKind(t *testing.T) {
	p, err := NewProducer(Config{
		Brokers: newCluster(t),
		Topics:  map[typepb.LogType]sztopic.Topic{},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = p.Shutdown(context.Background()) })

	p.Export(typepb.LogType_LOG_TYPE_HTTP_INGRESS, szlog.LevelInfo, "x",
		&secpb.SecRuleEvent{})

	assert.Equal(t, uint64(1), p.Dropped())
}

// TestProducerBufferBounded while Kafka is down the events held are bounded
// in bytes, and the ones that do not fit are dropped and counted.
func TestProducerBufferBounded(t *testing.T) {
	cluster, err := kfake.NewCluster()
	require.NoError(t, err)
	p, err := NewProducer(Config{Brokers: cluster.ListenAddrs()})
	require.NoError(t, err)
	cluster.Close()

	const events, size = 100, 900_000
	event := &httppb.IngressEvent{Headers: strings.Repeat("a", size)}
	for range events {
		p.Export(typepb.LogType_LOG_TYPE_HTTP_INGRESS, szlog.LevelInfo,
			"x", event)
	}

	assert.LessOrEqual(t, p.client.BufferedProduceBytes(),
		int64(_maxBufferedBytes))
	fit := int64(_maxBufferedBytes / size)
	assert.InDelta(t, fit, p.client.BufferedProduceRecords(), 1)
	assert.Eventually(t, func() bool {
		return p.Dropped() >= uint64(events-fit)
	}, 5*time.Second, 10*time.Millisecond)

	ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
	defer cancel()
	assert.Error(t, p.Shutdown(ctx))
}

func TestNewProducerNoBrokers(t *testing.T) {
	_, err := NewProducer(Config{})

	require.ErrorIs(t, err, errNoBrokers)
}

func TestConfigOf(t *testing.T) {
	ep := Endpoint{
		Brokers: []string{"a:9092", "b:9092"},
		TLS:     &tls.Config{MinVersion: tls.VersionTLS12},
	}

	cfg := ConfigOf(ep, "svc")

	assert.Equal(t, ep.Brokers, cfg.Brokers)
	assert.Same(t, ep.TLS, cfg.TLS)
	assert.Equal(t, "svc", cfg.ServiceName)
}

func TestConfigOfOptions(t *testing.T) {
	topics := map[typepb.LogType]sztopic.Topic{
		typepb.LogType_LOG_TYPE_HTTP_INGRESS: "h",
	}

	cfg := ConfigOf(Endpoint{Brokers: []string{"a:9092"}}, "svc",
		WithTopics(topics),
		WithTopicPartitions(3),
		WithReplicationFactor(2),
	)
	topics[typepb.LogType_LOG_TYPE_HTTP_INGRESS] = "changed"

	assert.Equal(t,
		map[typepb.LogType]sztopic.Topic{
			typepb.LogType_LOG_TYPE_HTTP_INGRESS: "h",
		},
		cfg.Topics, "topics copied")
	assert.Equal(t, int32(3), cfg.Partitions)
	assert.Equal(t, int16(2), cfg.ReplicationFactor)
}

func TestConfigOfNoOptions(t *testing.T) {
	cfg := ConfigOf(Endpoint{Brokers: []string{"a:9092"}}, "svc")

	assert.Nil(t, cfg.Topics)
	assert.Zero(t, cfg.Partitions)
	assert.Zero(t, cfg.ReplicationFactor)
}

// partitionsOf returns the partitions of each topic of the brokers.
func partitionsOf(t *testing.T, brokers []string) map[string]int {
	t.Helper()
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	require.NoError(t, err)
	defer client.Close()

	details, err := kadm.NewClient(client).ListTopics(t.Context())
	require.NoError(t, err)

	got := make(map[string]int, len(details))
	for _, d := range details {
		got[d.Topic] = len(d.Partitions)
	}

	return got
}

func TestProducerCreatesTopics(t *testing.T) {
	cluster, err := kfake.NewCluster(
		kfake.SeedTopics(1, sztopic.EventHTTPSecRule.String()))
	require.NoError(t, err)
	t.Cleanup(cluster.Close)
	brokers := cluster.ListenAddrs()

	p, err := NewProducer(Config{Brokers: brokers, ServiceName: "edge"})
	require.NoError(t, err)
	require.NoError(t, p.Shutdown(t.Context()))

	got := partitionsOf(t, brokers)
	assert.Equal(t, 1, got[sztopic.EventHTTPSecRule.String()],
		"existing topic kept")
	for _, topic := range DefaultTopics() {
		if topic != sztopic.EventHTTPSecRule {
			assert.Equal(t, DefaultTopicPartitions, got[topic.String()], topic)
		}
	}
}

func TestProducerStartsWhenCreateFails(t *testing.T) {
	cluster, err := kfake.NewCluster(kfake.NumBrokers(1))
	require.NoError(t, err)
	t.Cleanup(cluster.Close)
	brokers := cluster.ListenAddrs()

	// 3 replicas do not fit on 1 broker: every creation fails.
	p, err := NewProducer(ConfigOf(Endpoint{Brokers: brokers}, "edge",
		WithReplicationFactor(3)))
	require.NoError(t, err)
	require.NoError(t, p.Shutdown(t.Context()))

	assert.Empty(t, partitionsOf(t, brokers))
}

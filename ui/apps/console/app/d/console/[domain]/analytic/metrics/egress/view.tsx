'use client';

import { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import {
  COUNT,
  HBAR,
  LINE,
  P50,
  P95,
  P99,
  PERCENT,
  SUM,
  cardsOf,
  type Card,
} from '../components/cards';
import { MetricsPage } from '../components/metrics-page';

const { panel, stat, lines, peak } = cardsOf(EventKind.EVENT_KIND_HTTP_EGRESS);

const LATENCY = 'latency_micros';
// The Content-Length of the answers: a streamed body has none, left out
const BYTES = 'content_length';
// The answers of a failing origin, 502 when it was unreachable
const FAILED = ['status|gte:500'];

// The numbers, in one row
const STATS: Card[] = [
  stat('originRequests', 2, { metric: COUNT }),
  peak('peakRequests', 2),
  stat('originErrors', 2, { metric: COUNT, filters: FAILED }),
  stat('originBytes', 2, { metric: SUM, field: BYTES }),
  stat('p95Latency', 2, { metric: P95, field: LATENCY }),
  stat('p99Latency', 2, { metric: P99, field: LATENCY }),
];

// The charts over time two by two, the shares of the whole and the top paths last
const PANELS: Card[] = [
  // every code, folded into its class (byStatusClass)
  panel('requestsByStatus', LINE, 6, { metric: COUNT, groupBy: 'status', limit: 10 }),
  lines('latency', 6, [
    ['p50', { metric: P50, field: LATENCY }],
    ['p95', { metric: P95, field: LATENCY }],
    ['p99', { metric: P99, field: LATENCY }],
  ]),
  panel('requestsByUpstream', LINE, 6, { metric: COUNT, groupBy: 'upstream' }),
  panel('latencyByUpstream', LINE, 6, { metric: P95, field: LATENCY, groupBy: 'upstream' }),
  panel('errorsByUpstream', LINE, 6, { metric: COUNT, groupBy: 'upstream', filters: FAILED }),
  panel('bytesByUpstream', LINE, 6, { metric: SUM, field: BYTES, groupBy: 'upstream' }),
  panel('contentTypeShare', PERCENT, 12, { metric: COUNT, groupBy: 'content_type' }),
  panel('slowPaths', HBAR, 6, { metric: P95, field: LATENCY, groupBy: 'path' }),
  panel('failingPaths', HBAR, 6, { metric: COUNT, groupBy: 'path', filters: FAILED }),
];

export default function View() {
  return (
    <MetricsPage title="egressTitle" subtitle="egressSubtitle" stats={STATS} panels={PANELS} />
  );
}

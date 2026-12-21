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

const { panel, stat, lines, peak } = cardsOf(EventKind.EVENT_KIND_HTTP_INGRESS);

const DURATION = 'duration_micros';

// The numbers, in one row
const STATS: Card[] = [
  stat('requests', 2, { metric: COUNT }),
  peak('peakRequests', 2),
  stat('bandwidthOut', 2, { metric: SUM, field: 'response_bytes' }),
  stat('bandwidthIn', 2, { metric: SUM, field: 'request_bytes' }),
  stat('p95Duration', 2, { metric: P95, field: DURATION }),
  stat('p99Duration', 2, { metric: P99, field: DURATION }),
];

// The charts over time two by two, the shares of the whole and the top paths last
const PANELS: Card[] = [
  // every code, folded into its class (byStatusClass)
  panel('requestsByStatus', LINE, 6, {
    metric: COUNT,
    groupBy: 'status',
    limit: 10,
  }),
  panel('requestsByMethod', LINE, 6, {
    metric: COUNT,
    groupBy: 'method',
  }),
  lines('bandwidth', 6, [
    ['bytesOut', { metric: SUM, field: 'response_bytes' }],
    ['bytesIn', { metric: SUM, field: 'request_bytes' }],
  ]),
  lines('duration', 6, [
    ['p50', { metric: P50, field: DURATION }],
    ['p95', { metric: P95, field: DURATION }],
    ['p99', { metric: P99, field: DURATION }],
  ]),
  panel('protocolShare', PERCENT, 12, {
    metric: COUNT,
    groupBy: 'protocol',
  }),
  panel('countryShare', PERCENT, 12, {
    metric: COUNT,
    groupBy: 'country',
  }),
  panel('slowPaths', HBAR, 6, {
    metric: P95,
    field: DURATION,
    groupBy: 'path',
  }),
  panel('heavyPaths', HBAR, 6, {
    metric: SUM,
    field: 'response_bytes',
    groupBy: 'path',
  }),
];

export default function View() {
  return <MetricsPage title="title" subtitle="subtitle" stats={STATS} panels={PANELS} />;
}

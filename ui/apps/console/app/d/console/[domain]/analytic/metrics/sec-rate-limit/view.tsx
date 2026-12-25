'use client';

import { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import { AREA, COUNT, DISTINCT, HBAR, cardsOf, type Card } from '../components/cards';
import { MetricsPage } from '../components/metrics-page';

// An event is a request over a limiter, answered 429: they all have the same
// action, so nothing is split by it
const { panel, stat, lines, peak } = cardsOf(EventKind.EVENT_KIND_SECRATELIMIT);
// All the traffic, to tell how much of it the limiters reject
const TRAFFIC = { kind: EventKind.EVENT_KIND_HTTP_INGRESS };

// The numbers, in one row
const STATS: Card[] = [
  stat('requests', 2, { ...TRAFFIC, metric: COUNT }),
  stat('rateLimitRejected', 2, { metric: COUNT }),
  peak('rateLimitPeak', 2),
  stat('clientIps', 2, { ...TRAFFIC, metric: DISTINCT, field: 'client_ip' }),
  stat('rateLimitIps', 2, { metric: DISTINCT, field: 'request_ip' }),
  stat('rateLimitPaths', 2, { metric: DISTINCT, field: 'request_path' }),
];

// The charts over time first, then the top values
const PANELS: Card[] = [
  // lines: the rejected requests are some of the others
  lines('rateLimitTraffic', 6, [
    ['requests', { ...TRAFFIC, metric: COUNT }],
    ['rateLimitRejected', { metric: COUNT }],
  ]),
  // one address: a client to block; many: a limit too low, or an attack
  panel('rateLimitIpsOverTime', AREA, 6, { metric: DISTINCT, field: 'request_ip' }),
  // an event also names the limiters matched before the exceeded one
  panel('rateLimitTopLimiters', HBAR, 4, { metric: COUNT, groupBy: 'matched_secrule_ids' }),
  panel('rateLimitTopIps', HBAR, 4, { metric: COUNT, groupBy: 'request_ip' }),
  panel('rateLimitTopPaths', HBAR, 4, { metric: COUNT, groupBy: 'request_path' }),
];

export default function View() {
  return (
    <MetricsPage
      title="rateLimitTitle"
      subtitle="rateLimitSubtitle"
      stats={STATS}
      panels={PANELS}
    />
  );
}

'use client';

import { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import { TrafficActionType } from '@sentinez/proto/sentinez/types/security/v1/rule';
import { BAR, COUNT, DISTINCT, HBAR, PIE, cardsOf, where, type Card } from '../components/cards';
import { MetricsPage } from '../components/metrics-page';

const { panel, stat, peak } = cardsOf(EventKind.EVENT_KIND_TRAFFICRULE);

// A request is logged with one action: its redirect, else that of its
// matched rule of the higher priority
const REDIRECTED = where('action', TrafficActionType.TRAFFIC_ACTION_TYPE_REDIRECT);
const ROUTED = where('action', TrafficActionType.TRAFFIC_ACTION_TYPE_ROUTE_TO);
const HEADER = where('action', TrafficActionType.TRAFFIC_ACTION_TYPE_MODIFY_HEADER);

// The numbers, in one row
const STATS: Card[] = [
  stat('matches', 2, { metric: COUNT }),
  peak('peakRequests', 2),
  stat('trafficRedirects', 2, { metric: COUNT, filters: REDIRECTED }),
  stat('trafficRouted', 2, { metric: COUNT, filters: ROUTED }),
  stat('trafficHeaders', 2, { metric: COUNT, filters: HEADER }),
  stat('clientIps', 2, { metric: DISTINCT, field: 'request_ip' }),
];

// What was done over time and in all, then the top values
const PANELS: Card[] = [
  panel('matchesByAction', BAR, 8, { metric: COUNT, groupBy: 'action' }),
  panel('actionShare', PIE, 4, { metric: COUNT, groupBy: 'action' }),
  // a request counts once in each rule it matched
  panel('topRules', HBAR, 4, { metric: COUNT, groupBy: 'matched_trafficrule_ids' }),
  panel('topPaths', HBAR, 4, { metric: COUNT, groupBy: 'request_path' }),
  panel('topIps', HBAR, 4, { metric: COUNT, groupBy: 'request_ip' }),
  panel('trafficRedirectedPaths', HBAR, 6, {
    metric: COUNT,
    groupBy: 'request_path',
    filters: REDIRECTED,
  }),
  panel('trafficRoutedPaths', HBAR, 6, {
    metric: COUNT,
    groupBy: 'request_path',
    filters: ROUTED,
  }),
];

export default function View() {
  return (
    <MetricsPage title="trafficTitle" subtitle="trafficSubtitle" stats={STATS} panels={PANELS} />
  );
}

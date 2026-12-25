'use client';

import { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import { CacheStatus } from '@sentinez/proto/sentinez/types/delivery/v1/event';
import {
  BAR,
  COUNT,
  DISTINCT,
  HBAR,
  PERCENT,
  PIE,
  cardsOf,
  where,
  type Card,
} from '../components/cards';
import { MetricsPage } from '../components/metrics-page';

const { panel, stat, peak } = cardsOf(EventKind.EVENT_KIND_CDNRULE);

const HIT = where('cache_status', CacheStatus.CACHE_STATUS_HIT);
const MISS = where('cache_status', CacheStatus.CACHE_STATUS_MISS);
const BYPASS = where('cache_status', CacheStatus.CACHE_STATUS_BYPASS);

// The numbers, in one row
const STATS: Card[] = [
  stat('matches', 2, { metric: COUNT }),
  peak('peakRequests', 2),
  stat('cdnHits', 2, { metric: COUNT, filters: HIT }),
  stat('cdnMisses', 2, { metric: COUNT, filters: MISS }),
  stat('cdnBypasses', 2, { metric: COUNT, filters: BYPASS }),
  // many misses of few paths: the cache does not keep them long enough
  stat('cdnPathsMissed', 2, { metric: DISTINCT, field: 'request_path', filters: MISS }),
];

// The charts over time first, the top paths last
const PANELS: Card[] = [
  // the part of the hits is the hit rate
  panel('cdnStatusShare', PERCENT, 8, { metric: COUNT, groupBy: 'cache_status' }),
  panel('cdnByStatus', PIE, 4, { metric: COUNT, groupBy: 'cache_status' }),
  panel('matchesByRule', BAR, 4, { metric: COUNT, groupBy: 'matched_cdnrule_id' }),
  panel('cdnMissesByRule', BAR, 4, { metric: COUNT, groupBy: 'matched_cdnrule_id', filters: MISS }),
  panel('cdnBypassesByRule', BAR, 4, {
    metric: COUNT,
    groupBy: 'matched_cdnrule_id',
    filters: BYPASS,
  }),
  panel('cdnMissedPaths', HBAR, 4, { metric: COUNT, groupBy: 'request_path', filters: MISS }),
  panel('cdnBypassedPaths', HBAR, 4, { metric: COUNT, groupBy: 'request_path', filters: BYPASS }),
  panel('cdnHitPaths', HBAR, 4, { metric: COUNT, groupBy: 'request_path', filters: HIT }),
];

export default function View() {
  return <MetricsPage title="cdnTitle" subtitle="cdnSubtitle" stats={STATS} panels={PANELS} />;
}

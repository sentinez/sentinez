'use client';

import { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import { RuleBehavior } from '@sentinez/proto/sentinez/types/security/v1/rule';
import {
  AVG,
  BAR,
  COUNT,
  DISTINCT,
  HBAR,
  MAX,
  cardsOf,
  where,
  type Card,
} from '../components/cards';
import { MetricsPage } from '../components/metrics-page';

const { panel, stat, lines, peak } = cardsOf(EventKind.EVENT_KIND_SECRULESET);

// The anomaly score of the request and of its response, added up
const SCORE = 'total_score';
// The other events are logged only: the engine detects without blocking
const BLOCKED = where('behavior', RuleBehavior.RULE_BEHAVIOR_DENY);

// The numbers, in one row
const STATS: Card[] = [
  stat('matches', 2, { metric: COUNT }),
  peak('peakRequests', 2),
  stat('blockedRequests', 2, { metric: COUNT, filters: BLOCKED }),
  stat('clientIps', 2, { metric: DISTINCT, field: 'request_ip' }),
  stat('rulesetAvgScore', 2, { metric: AVG, field: SCORE }),
  stat('rulesetMaxScore', 2, { metric: MAX, field: SCORE }),
];

// The charts over time first, then the top values
const PANELS: Card[] = [
  panel('rulesetByBehavior', BAR, 6, { metric: COUNT, groupBy: 'behavior' }),
  lines('rulesetScore', 6, [
    ['rulesetAverage', { metric: AVG, field: SCORE }],
    ['rulesetHighest', { metric: MAX, field: SCORE }],
  ]),
  // a request counts once in each severity, and in each rule, it matched
  panel('rulesetBySeverity', HBAR, 6, { metric: COUNT, groupBy: 'severities' }),
  panel('topRules', HBAR, 6, { metric: COUNT, groupBy: 'matched_rule_ids' }),
  panel('topIps', HBAR, 4, { metric: COUNT, groupBy: 'request_ip' }),
  panel('topPaths', HBAR, 4, { metric: COUNT, groupBy: 'request_path' }),
  panel('rulesetPathScores', HBAR, 4, { metric: AVG, field: SCORE, groupBy: 'request_path' }),
];

export default function View() {
  return (
    <MetricsPage title="rulesetTitle" subtitle="rulesetSubtitle" stats={STATS} panels={PANELS} />
  );
}

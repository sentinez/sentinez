'use client';

import { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import { SecurityActionType } from '@sentinez/proto/sentinez/types/security/v1/rule';
import {
  BAR,
  COUNT,
  DISTINCT,
  HBAR,
  LINE,
  PIE,
  cardsOf,
  where,
  type Card,
} from '../components/cards';
import { MetricsPage } from '../components/metrics-page';

const { panel, stat, peak } = cardsOf(EventKind.EVENT_KIND_SECRULE);

// An event has one action, that of the rule that decided
const BLOCKED = where('action', SecurityActionType.SECURITY_ACTION_TYPE_BLOCK);
// A client that already solved the challenge matches too, and goes through
const CHALLENGED = where('action', SecurityActionType.SECURITY_ACTION_TYPE_CHALLENGE);

// The numbers, in one row
const STATS: Card[] = [
  stat('matches', 2, { metric: COUNT }),
  peak('peakRequests', 2),
  stat('blockedRequests', 2, { metric: COUNT, filters: BLOCKED }),
  stat('secRuleChallenged', 2, { metric: COUNT, filters: CHALLENGED }),
  stat('clientIps', 2, { metric: DISTINCT, field: 'request_ip' }),
  stat('pathsHit', 2, { metric: DISTINCT, field: 'request_path' }),
];

// What was done over time and in all, then the top values, of the matches and
// of the blocked ones
const PANELS: Card[] = [
  panel('matchesByAction', BAR, 8, { metric: COUNT, groupBy: 'action' }),
  panel('actionShare', PIE, 4, { metric: COUNT, groupBy: 'action' }),
  // many addresses at once: a distributed attack, or a rule too broad; lines,
  // as an address may be in several actions
  panel('secRuleIpsByAction', LINE, 6, {
    metric: DISTINCT,
    field: 'request_ip',
    groupBy: 'action',
  }),
  // a request counts once in each rule it matched
  panel('topRules', HBAR, 6, { metric: COUNT, groupBy: 'matched_secrule_ids' }),
  panel('topIps', HBAR, 6, { metric: COUNT, groupBy: 'request_ip' }),
  panel('topPaths', HBAR, 6, { metric: COUNT, groupBy: 'request_path' }),
  panel('secRuleBlockedIps', HBAR, 6, { metric: COUNT, groupBy: 'request_ip', filters: BLOCKED }),
  panel('secRuleBlockedPaths', HBAR, 6, {
    metric: COUNT,
    groupBy: 'request_path',
    filters: BLOCKED,
  }),
];

export default function View() {
  return (
    <MetricsPage title="secRuleTitle" subtitle="secRuleSubtitle" stats={STATS} panels={PANELS} />
  );
}

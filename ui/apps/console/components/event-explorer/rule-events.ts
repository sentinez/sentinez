import { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';

/**
 * The events of each kind of rules: their page under analytic/logs, and the
 * field naming the rules an event matched
 */
export const RULE_EVENTS = {
  secRule: {
    kind: EventKind.EVENT_KIND_SECRULE,
    logs: 'sec-rule',
    field: 'matched_secrule_ids',
  },
  rateLimit: {
    kind: EventKind.EVENT_KIND_SECRATELIMIT,
    logs: 'sec-rate-limit',
    field: 'matched_secrule_ids',
  },
  trafficRule: {
    kind: EventKind.EVENT_KIND_TRAFFICRULE,
    logs: 'traffic-rule',
    field: 'matched_trafficrule_ids',
  },
  cdnRule: {
    kind: EventKind.EVENT_KIND_CDNRULE,
    logs: 'cdn-rule',
    field: 'matched_cdnrule_id',
  },
  waitingRoom: {
    kind: EventKind.EVENT_KIND_WAITINGROOM,
    logs: 'waiting-room',
    field: 'matched_waitingroom_id',
  },
} as const;

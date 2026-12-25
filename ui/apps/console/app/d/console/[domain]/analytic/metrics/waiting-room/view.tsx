'use client';

import { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import { WaitingRoomOutcome } from '@sentinez/proto/sentinez/types/delivery/v1/event';
import {
  AREA,
  BAR,
  COUNT,
  DISTINCT,
  HBAR,
  LINE,
  cardsOf,
  where,
  type Card,
} from '../components/cards';
import { MetricsPage } from '../components/metrics-page';

const { panel, stat, peak } = cardsOf(EventKind.EVENT_KIND_WAITINGROOM);

// Not two parts of the visitors, so neither stacked nor a share: a visitor in the queue
// is logged at each refresh of the waiting page, and not when let in later
const ADMITTED = where('outcome', WaitingRoomOutcome.WAITING_ROOM_OUTCOME_ADMITTED);
const QUEUED = where('outcome', WaitingRoomOutcome.WAITING_ROOM_OUTCOME_QUEUED);

const ROOM = 'matched_waitingroom_id';

// The numbers, in one row
const STATS: Card[] = [
  stat('roomAdmitted', 2, { metric: COUNT, filters: ADMITTED }),
  stat('roomQueued', 2, { metric: COUNT, filters: QUEUED }),
  peak('roomPeak', 2),
  stat('roomAdmittedIps', 2, { metric: DISTINCT, field: 'request_ip', filters: ADMITTED }),
  // the nearest to the visitors who waited
  stat('roomQueuedIps', 2, { metric: DISTINCT, field: 'request_ip', filters: QUEUED }),
  stat('roomQueuing', 2, { metric: DISTINCT, field: ROOM, filters: QUEUED }),
];

// The charts over time two by two, the top values last
const PANELS: Card[] = [
  panel('roomByOutcome', LINE, 6, { metric: COUNT, groupBy: 'outcome' }),
  panel('roomQueuedIpsOverTime', AREA, 6, {
    metric: DISTINCT,
    field: 'request_ip',
    filters: QUEUED,
  }),
  panel('roomAdmittedByRoom', BAR, 6, { metric: COUNT, groupBy: ROOM, filters: ADMITTED }),
  panel('roomQueuedByRoom', BAR, 6, { metric: COUNT, groupBy: ROOM, filters: QUEUED }),
  panel('roomQueuedPaths', HBAR, 6, {
    metric: COUNT,
    groupBy: 'request_path',
    filters: QUEUED,
  }),
  panel('roomQueuedTopIps', HBAR, 6, { metric: COUNT, groupBy: 'request_ip', filters: QUEUED }),
];

export default function View() {
  return <MetricsPage title="roomTitle" subtitle="roomSubtitle" stats={STATS} panels={PANELS} />;
}

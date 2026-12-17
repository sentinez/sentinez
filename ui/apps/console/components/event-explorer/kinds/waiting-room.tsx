'use client';

import { useMemo } from 'react';
import { useTranslations } from 'next-intl';

import { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import {
  WaitingRoomEvent,
  WaitingRoomOutcome,
} from '@sentinez/proto/sentinez/types/delivery/v1/event';
import { useDomain } from '@/hooks/use-domain';
import { listWaitingRoomEvents, type ApiOptions } from '@/lib/api/analytic';
import type { EventConfig, ListRequest } from '../types';
import { STATUS_COLORS } from '../status';
import { ruleEventConfig } from './rule';
import { MonoCell, listOf, type LogsTranslator } from './shared';

// The key of the Logs messages of each waiting room outcome
const OUTCOME_KEYS: Partial<Record<WaitingRoomOutcome, 'admitted' | 'queued'>> = {
  [WaitingRoomOutcome.WAITING_ROOM_OUTCOME_ADMITTED]: 'admitted',
  [WaitingRoomOutcome.WAITING_ROOM_OUTCOME_QUEUED]: 'queued',
};

// The outcomes drawn as a series: the visitors let in, the ones kept waiting
const OUTCOMES = [
  [WaitingRoomOutcome.WAITING_ROOM_OUTCOME_ADMITTED, STATUS_COLORS.s2xx],
  [WaitingRoomOutcome.WAITING_ROOM_OUTCOME_QUEUED, STATUS_COLORS.s4xx],
] as const;

const BADGE_VARIANT: Record<
  WaitingRoomOutcome,
  'default' | 'secondary' | 'destructive' | 'outline'
> = {
  [WaitingRoomOutcome.WAITING_ROOM_OUTCOME_UNSPECIFIED]: 'outline',
  [WaitingRoomOutcome.WAITING_ROOM_OUTCOME_ADMITTED]: 'default',
  [WaitingRoomOutcome.WAITING_ROOM_OUTCOME_QUEUED]: 'secondary',
  [WaitingRoomOutcome.UNRECOGNIZED]: 'outline',
};

/** The label of a waiting room outcome */
export const outcomeLabel = (t: LogsTranslator, o: WaitingRoomOutcome): string => {
  const key = OUTCOME_KEYS[o];
  return key ? t(`outcome.${key}`) : String(o);
};

const list = async (req: ListRequest, options?: ApiOptions) =>
  (await listWaitingRoomEvents(req, options)).events;

// The place of a visitor in the queue, none once admitted
const positionOf = (e: WaitingRoomEvent) => (e.position > 0 ? String(e.position) : '');

/** The explorer of the visitors the waiting rooms admitted or queued */
export function useWaitingRoomConfig(): EventConfig<WaitingRoomEvent> {
  const t = useTranslations('Logs');
  const domain = useDomain();
  return useMemo(() => {
    return ruleEventConfig<WaitingRoomEvent, WaitingRoomOutcome>(t, {
      kind: EventKind.EVENT_KIND_WAITINGROOM,
      title: t('waitingRoom.title'),
      subtitle: t('waitingRoom.subtitle'),
      list,
      rulesColumn: 'waitingRooms',
      rulesField: 'matched_waitingroom_id',
      idsOf: (e) => listOf(e.matchedWaitingroomId),
      ruleHref: (id) => `/d/console/${domain}/delivery/waiting-room/${encodeURIComponent(id)}`,
      keyField: 'outcome',
      keyColumn: 'outcome',
      keyOf: (e) => e.outcome,
      keys: OUTCOMES,
      keyLabel: (o) => outcomeLabel(t, o),
      badgeVariant: BADGE_VARIANT,
      messagesOf: (e) => listOf(e.message),
      columns: [
        {
          id: 'position',
          size: 90,
          header: t('column.position'),
          cell: ({ row }) => <MonoCell value={positionOf(row.original)} />,
        },
      ],
      rows: (e) => [
        [t('column.position'), positionOf(e) || '—'],
        [t('column.ticket'), String(e.ticket)],
      ],
      toJSON: (e) => WaitingRoomEvent.toJSON(e),
    });
  }, [t, domain]);
}

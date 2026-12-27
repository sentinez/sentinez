'use client';

import { RULE_EVENTS } from '@/components/event-explorer/rule-events';
import { RuleListView } from '@/components/rule-list-view';
import { deleteWaitingRoomRule, listWaitingRoomRules, type Pages } from '@/lib/api/delivery';

async function list(page: Pages, resourceId: string, signal: AbortSignal) {
  const res = await listWaitingRoomRules({ page, resourceIds: [resourceId] }, { signal });
  return { items: res.waitingroomrules, total: res.total };
}

const remove = (id: string) => deleteWaitingRoomRule({ id });

export default function View() {
  return (
    <RuleListView
      namespace="WaitingRoomRule"
      path="waiting-room"
      list={list}
      remove={remove}
      events={RULE_EVENTS.waitingRoom}
    />
  );
}

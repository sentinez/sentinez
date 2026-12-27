'use client';

import { useCallback } from 'react';
import { RULE_EVENTS } from '@/components/event-explorer/rule-events';
import { RuleListView } from '@/components/rule-list-view';
import { useSecurityOptions } from '@/hooks/use-security-options';
import { deleteTrafficRule, listTrafficRules, type Pages } from '@/lib/api/delivery';
import { TRAFFIC_ACTION_TYPE_BADGE_VARIANT } from '@/lib/type/security';
import { TrafficRule } from '@sentinez/proto/sentinez/apps/delivery/v1/model';

async function list(page: Pages, resourceId: string, signal: AbortSignal) {
  const res = await listTrafficRules({ page, resourceIds: [resourceId] }, { signal });
  return { items: res.trafficrules, total: res.total };
}

const remove = (id: string) => deleteTrafficRule({ id });

export default function View() {
  const { trafficActionTypeLabel } = useSecurityOptions();
  const actionOf = useCallback(
    (rule: TrafficRule) => ({
      variant: TRAFFIC_ACTION_TYPE_BADGE_VARIANT[rule.action],
      label: trafficActionTypeLabel(rule.action),
    }),
    [trafficActionTypeLabel],
  );

  return (
    <RuleListView
      namespace="TrafficRule"
      path="traffic-rule"
      list={list}
      remove={remove}
      events={RULE_EVENTS.trafficRule}
      actionOf={actionOf}
    />
  );
}

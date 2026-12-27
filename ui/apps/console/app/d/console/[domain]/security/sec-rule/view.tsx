'use client';

import { useCallback } from 'react';
import { RULE_EVENTS } from '@/components/event-explorer/rule-events';
import { RuleListView } from '@/components/rule-list-view';
import { useSecurityOptions } from '@/hooks/use-security-options';
import { deleteSecRule, listSecRules, type Pages } from '@/lib/api/security';
import { ACTION_TYPE_BADGE_VARIANT } from '@/lib/type/security';
import { SecRule } from '@sentinez/proto/sentinez/apps/security/v1/model';

async function list(page: Pages, resourceId: string, signal: AbortSignal) {
  const res = await listSecRules({ page, resourceIds: [resourceId] }, { signal });
  return { items: res.secrules, total: res.total };
}

const remove = (id: string) => deleteSecRule({ id });

export default function View() {
  const { actionTypeLabel } = useSecurityOptions();
  const actionOf = useCallback(
    (rule: SecRule) => ({
      variant: ACTION_TYPE_BADGE_VARIANT[rule.action],
      label: actionTypeLabel(rule.action),
    }),
    [actionTypeLabel],
  );

  return (
    <RuleListView
      namespace="SecRule"
      path="sec-rule"
      list={list}
      remove={remove}
      events={RULE_EVENTS.secRule}
      actionOf={actionOf}
    />
  );
}

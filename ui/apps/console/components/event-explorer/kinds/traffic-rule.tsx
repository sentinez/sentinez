'use client';

import { useMemo } from 'react';
import { useTranslations } from 'next-intl';

import { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import type { TrafficActionType } from '@sentinez/proto/sentinez/types/security/v1/rule';
import { TrafficRuleEvent } from '@sentinez/proto/sentinez/types/delivery/v1/event';
import { useSecurityOptions } from '@/hooks/use-security-options';
import { useDomain } from '@/hooks/use-domain';
import { listTrafficRuleEvents, type ApiOptions } from '@/lib/api/analytic';
import { TRAFFIC_ACTION_TYPE_BADGE_VARIANT } from '@/lib/type/security';
import type { EventConfig, ListRequest } from '../types';
import { TRAFFIC_ACTION_COLORS } from '../status';
import { ruleEventConfig } from './rule';
import { RULE_EVENTS } from '../rule-events';

const list = async (req: ListRequest, options?: ApiOptions) =>
  (await listTrafficRuleEvents(req, options)).events;

/** The explorer of the requests matched by the traffic rules */
export function useTrafficRuleConfig(): EventConfig<TrafficRuleEvent> {
  const t = useTranslations('Logs');
  const { trafficActionTypeLabel } = useSecurityOptions();
  const domain = useDomain();
  return useMemo(
    () =>
      ruleEventConfig<TrafficRuleEvent, TrafficActionType>(t, {
        kind: EventKind.EVENT_KIND_TRAFFICRULE,
        title: t('trafficRule.title'),
        subtitle: t('trafficRule.subtitle'),
        list,
        rulesColumn: 'trafficRules',
        rulesField: RULE_EVENTS.trafficRule.field,
        idsOf: (e) => e.matchedTrafficruleIds,
        ruleHref: (id) => `/d/console/${domain}/delivery/traffic-rule/${encodeURIComponent(id)}`,
        keyField: 'action',
        keyColumn: 'action',
        keyOf: (e) => e.action,
        keys: TRAFFIC_ACTION_COLORS,
        keyLabel: trafficActionTypeLabel,
        messagesOf: (e) => e.messages,
        badgeVariant: TRAFFIC_ACTION_TYPE_BADGE_VARIANT,
        toJSON: (e) => TrafficRuleEvent.toJSON(e),
      }),
    [t, trafficActionTypeLabel, domain],
  );
}

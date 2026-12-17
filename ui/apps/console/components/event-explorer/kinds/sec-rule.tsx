'use client';

import { useMemo } from 'react';
import { useTranslations } from 'next-intl';

import { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import { SecurityActionType } from '@sentinez/proto/sentinez/types/security/v1/rule';
import { SecRuleEvent } from '@sentinez/proto/sentinez/types/security/v1/secrule_event';
import { useSecurityOptions } from '@/hooks/use-security-options';
import { listSecRateLimitEvents, listSecRuleEvents, type ApiOptions } from '@/lib/api/analytic';
import { ACTION_TYPE_BADGE_VARIANT } from '@/lib/type/security';
import type { EventConfig, ListRequest } from '../types';
import { useDomain } from '@/hooks/use-domain';
import { STATUS_COLORS } from '../status';
import { ruleEventConfig } from './rule';

// SecRuleKind the two tables of secpb.SecRuleEvent
export type SecRuleKind = 'secRule' | 'rateLimit';

const KINDS = {
  secRule: {
    kind: EventKind.EVENT_KIND_SECRULE,
    list: async (req: ListRequest, options?: ApiOptions) =>
      (await listSecRuleEvents(req, options)).events,
    // the security page of the matched rules
    rulePage: 'sec-rule',
    rulesColumn: 'secRules',
    // the actions drawn as a series, the others as `other`
    keys: [
      [SecurityActionType.SECURITY_ACTION_TYPE_BLOCK, STATUS_COLORS.s5xx],
      [SecurityActionType.SECURITY_ACTION_TYPE_CHALLENGE, STATUS_COLORS.s4xx],
      [SecurityActionType.SECURITY_ACTION_TYPE_SET_TAG, STATUS_COLORS.s3xx],
      [SecurityActionType.SECURITY_ACTION_TYPE_LOG, STATUS_COLORS.s2xx],
    ],
  },
  rateLimit: {
    kind: EventKind.EVENT_KIND_SECRATELIMIT,
    list: async (req: ListRequest, options?: ApiOptions) =>
      (await listSecRateLimitEvents(req, options)).events,
    rulePage: 'sec-rate-limit',
    rulesColumn: 'rateLimiters',
    keys: [[SecurityActionType.SECURITY_ACTION_TYPE_RATE_LIMIT, STATUS_COLORS.s4xx]],
  },
} as const;

/** The explorer of the SecRule matches, or of the rate limit rejections */
export function useSecRuleConfig(which: SecRuleKind): EventConfig<SecRuleEvent> {
  const t = useTranslations('Logs');
  const { actionTypeLabel } = useSecurityOptions();
  const domain = useDomain();
  return useMemo(() => {
    const spec = KINDS[which];
    return ruleEventConfig<SecRuleEvent, SecurityActionType>(t, {
      ...spec,
      title: t(`${which}.title`),
      subtitle: t(`${which}.subtitle`),
      rulesField: 'matched_secrule_ids',
      idsOf: (e) => e.matchedSecruleIds,
      ruleHref: (id) => `/d/console/${domain}/security/${spec.rulePage}/${encodeURIComponent(id)}`,
      keyField: 'action',
      keyColumn: 'action',
      keyOf: (e) => e.action,
      keyLabel: actionTypeLabel,
      messagesOf: (e) => e.messages,
      badgeVariant: ACTION_TYPE_BADGE_VARIANT,
      toJSON: (e) => SecRuleEvent.toJSON(e),
      sections: (e) => [{ title: t('detail.tags'), pairs: Object.entries(e.tags) }],
    });
  }, [t, which, actionTypeLabel, domain]);
}

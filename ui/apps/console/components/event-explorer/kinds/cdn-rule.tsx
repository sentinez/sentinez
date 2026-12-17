'use client';

import { useMemo } from 'react';
import { useTranslations } from 'next-intl';

import { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import { CDNRuleEvent, CacheStatus } from '@sentinez/proto/sentinez/types/delivery/v1/event';
import { useDomain } from '@/hooks/use-domain';
import { listCDNRuleEvents, type ApiOptions } from '@/lib/api/analytic';
import type { EventConfig, ListRequest } from '../types';
import { STATUS_COLORS } from '../status';
import { ruleEventConfig } from './rule';
import { MonoCell, listOf, type LogsTranslator } from './shared';

// The key of the Logs messages of each cache status
const CACHE_STATUS_KEYS: Partial<Record<CacheStatus, 'hit' | 'miss' | 'bypass'>> = {
  [CacheStatus.CACHE_STATUS_HIT]: 'hit',
  [CacheStatus.CACHE_STATUS_MISS]: 'miss',
  [CacheStatus.CACHE_STATUS_BYPASS]: 'bypass',
};

// The cache statuses drawn as a series: a hit is served by the edge, a miss
// is stored, a bypass cannot be
const STATUSES = [
  [CacheStatus.CACHE_STATUS_HIT, STATUS_COLORS.s2xx],
  [CacheStatus.CACHE_STATUS_MISS, STATUS_COLORS.s4xx],
  [CacheStatus.CACHE_STATUS_BYPASS, STATUS_COLORS.s3xx],
] as const;

const BADGE_VARIANT: Record<CacheStatus, 'default' | 'secondary' | 'destructive' | 'outline'> = {
  [CacheStatus.CACHE_STATUS_UNSPECIFIED]: 'outline',
  [CacheStatus.CACHE_STATUS_HIT]: 'default',
  [CacheStatus.CACHE_STATUS_MISS]: 'secondary',
  [CacheStatus.CACHE_STATUS_BYPASS]: 'outline',
  [CacheStatus.UNRECOGNIZED]: 'outline',
};

/** The label of a cache status */
export const cacheStatusLabel = (t: LogsTranslator, s: CacheStatus): string => {
  const key = CACHE_STATUS_KEYS[s];
  return key ? t(`cacheStatus.${key}`) : String(s);
};

const list = async (req: ListRequest, options?: ApiOptions) =>
  (await listCDNRuleEvents(req, options)).events;

/** The explorer of the GET requests matched by the CDN rules */
export function useCDNRuleConfig(): EventConfig<CDNRuleEvent> {
  const t = useTranslations('Logs');
  const domain = useDomain();
  return useMemo(() => {
    return ruleEventConfig<CDNRuleEvent, CacheStatus>(t, {
      kind: EventKind.EVENT_KIND_CDNRULE,
      title: t('cdnRule.title'),
      subtitle: t('cdnRule.subtitle'),
      list,
      rulesColumn: 'cdnRules',
      rulesField: 'matched_cdnrule_id',
      idsOf: (e) => listOf(e.matchedCdnruleId),
      ruleHref: (id) => `/d/console/${domain}/delivery/cdn/${encodeURIComponent(id)}`,
      keyField: 'cache_status',
      keyColumn: 'cacheStatus',
      keyOf: (e) => e.cacheStatus,
      keys: STATUSES,
      keyLabel: (s) => cacheStatusLabel(t, s),
      badgeVariant: BADGE_VARIANT,
      messagesOf: (e) => listOf(e.message),
      columns: [
        {
          id: 'status',
          size: 80,
          header: t('column.status'),
          cell: ({ row }) => <MonoCell value={String(row.original.responseStatus)} />,
        },
      ],
      rows: (e) => [[t('column.status'), String(e.responseStatus)]],
      toJSON: (e) => CDNRuleEvent.toJSON(e),
    });
  }, [t, domain]);
}

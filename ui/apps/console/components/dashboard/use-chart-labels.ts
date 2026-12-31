'use client';

import { useMemo } from 'react';
import { useFormatter, useTranslations } from 'next-intl';

import { ChartUnit, type ChartQuery } from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import {
  RuleBehavior,
  type SecurityActionType,
  type TrafficActionType,
} from '@sentinez/proto/sentinez/types/security/v1/rule';
import type {
  CacheStatus,
  WaitingRoomOutcome,
} from '@sentinez/proto/sentinez/types/delivery/v1/event';
import { cacheStatusLabel } from '@/components/event-explorer/kinds/cdn-rule';
import { outcomeLabel } from '@/components/event-explorer/kinds/waiting-room';
import type { ColumnKey } from '@/components/event-explorer/kinds/shared';
import { KEY_EXCHANGE_COLORS, type KeyExchange } from '@/components/event-explorer/status';
import { useSecurityOptions } from '@/hooks/use-security-options';
import { durationOf } from '@/lib/latency';
import { compactBytes, compactNumber } from '@/lib/number';
import { KINDS, METRICS } from './chart-model';

// The column of the logs a field is labeled as, by its API name
const FIELD_COLUMNS: Record<string, ColumnKey> = {
  method: 'method',
  status: 'status',
  host: 'host',
  client_ip: 'clientIp',
  country: 'country',
  protocol: 'protocol',
  path: 'path',
  user_agent: 'userAgent',
  fingerprint: 'fingerprint',
  tls_group: 'tlsGroup',
  response_content_type: 'responseContentType',
  upstream: 'upstream',
  content_type: 'contentType',
  content_length: 'contentLength',
  latency_micros: 'latency',
  duration_micros: 'duration',
  request_bytes: 'requestBytes',
  response_bytes: 'responseBytes',
  bytes_in: 'bytesIn',
  bytes_out: 'bytesOut',
  packets_in: 'packetsIn',
  packets_out: 'packetsOut',
  matched_secrule_ids: 'secRules',
  matched_rule_ids: 'rules',
  matched_trafficrule_ids: 'trafficRules',
  matched_cdnrule_id: 'cdnRules',
  matched_waitingroom_id: 'waitingRooms',
  cache_status: 'cacheStatus',
  outcome: 'outcome',
  severities: 'severities',
  action: 'action',
  behavior: 'behavior',
  total_score: 'score',
  request_ip: 'clientIp',
  request_domain: 'domain',
  request_path: 'path',
};

const BEHAVIOR_KEYS: Partial<Record<RuleBehavior, 'deny' | 'allow' | 'log'>> = {
  [RuleBehavior.RULE_BEHAVIOR_DENY]: 'deny',
  [RuleBehavior.RULE_BEHAVIOR_ALLOW]: 'allow',
  [RuleBehavior.RULE_BEHAVIOR_LOG]: 'log',
};

/** The translated labels of the charts, and the format of their values */
export function useChartLabels() {
  const t = useTranslations('Dashboard');
  const tl = useTranslations('Logs');
  const format = useFormatter();
  const { actionTypeLabel, trafficActionTypeLabel } = useSecurityOptions();

  return useMemo(() => {
    const field = (name: string, kind?: EventKind) => {
      if (name === 'matched_secrule_ids' && kind === EventKind.EVENT_KIND_SECRATELIMIT) {
        return tl('column.rateLimiters');
      }
      const key = FIELD_COLUMNS[name];
      return key ? tl(`column.${key}`) : name;
    };
    // The value of a field, as its logs show it
    const value = (name: string, raw: string, kind?: EventKind) => {
      if (name === 'action') {
        return kind === EventKind.EVENT_KIND_TRAFFICRULE
          ? trafficActionTypeLabel(Number(raw) as TrafficActionType)
          : actionTypeLabel(Number(raw) as SecurityActionType);
      }
      if (name === 'cache_status') return cacheStatusLabel(tl, Number(raw) as CacheStatus);
      if (name === 'outcome') return outcomeLabel(tl, Number(raw) as WaitingRoomOutcome);
      if (name === 'behavior') {
        const key = BEHAVIOR_KEYS[Number(raw) as RuleBehavior];
        return key ? tl(`series.${key}`) : raw;
      }
      // a series of byKeyExchange; a TLS group is its own label
      if (name === 'tls_group' && raw in KEY_EXCHANGE_COLORS) {
        return tl(`keyExchange.${raw as KeyExchange}`);
      }
      return raw;
    };
    const metric = (q: ChartQuery) => {
      const key = METRICS.find((m) => m.value === q.metric)?.key ?? 'count';
      const name = t(`metricName.${key}`);
      return q.field ? `${name} · ${field(q.field, q.kind)}` : name;
    };
    // What a chart without a title is
    const query = (q: ChartQuery) => {
      const kind = KINDS.find((k) => k.value === q.kind);
      const parts = [kind ? t(`kind.${kind.key}`) : '', metric(q)];
      if (q.groupBy) parts.push(field(q.groupBy, q.kind));
      return parts.filter(Boolean).join(' · ');
    };
    const number = (n: number, unit: ChartUnit) => {
      switch (unit) {
        case ChartUnit.CHART_UNIT_MICROSECONDS:
          return durationOf(format, n);
        case ChartUnit.CHART_UNIT_BYTES:
          return compactBytes(n);
        default:
          return compactNumber(n);
      }
    };
    return { field, value, metric, query, number };
  }, [t, tl, format, actionTypeLabel, trafficActionTypeLabel]);
}

export type ChartLabels = ReturnType<typeof useChartLabels>;

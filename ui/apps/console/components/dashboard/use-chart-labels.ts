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
import type { ColumnKey } from '@/components/event-explorer/kinds/shared';
import { useSecurityOptions } from '@/hooks/use-security-options';
import { latencyMs } from '@/lib/latency';
import { compactNumber } from '@/lib/number';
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
  upstream: 'upstream',
  content_type: 'contentType',
  content_length: 'contentLength',
  latency_micros: 'latency',
  matched_secrule_ids: 'secRules',
  matched_rule_ids: 'rules',
  matched_trafficrule_ids: 'trafficRules',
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
      if (name === 'behavior') {
        const key = BEHAVIOR_KEYS[Number(raw) as RuleBehavior];
        return key ? tl(`series.${key}`) : raw;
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
          return latencyMs(format, n);
        case ChartUnit.CHART_UNIT_BYTES:
          return `${compactNumber(n)}B`;
        default:
          return compactNumber(n);
      }
    };
    return { field, value, metric, query, number };
  }, [t, tl, format, actionTypeLabel, trafficActionTypeLabel]);
}

export type ChartLabels = ReturnType<typeof useChartLabels>;

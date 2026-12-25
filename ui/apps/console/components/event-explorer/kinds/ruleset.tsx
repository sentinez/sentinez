'use client';

import { useMemo } from 'react';
import { useTranslations } from 'next-intl';

import { Badge } from '@sentinez/ui/components/badge';
import { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import { SecRulesetEvent } from '@sentinez/proto/sentinez/types/security/v1/ruleset_event';
import { RuleBehavior } from '@sentinez/proto/sentinez/types/security/v1/rule';
import { listSecRulesetEvents, type ApiOptions } from '@/lib/api/analytic';
import { BEHAVIOR_COLORS, STATUS_COLORS } from '../status';
import type { EventConfig, ListRequest } from '../types';
import {
  MonoCell,
  columnOf,
  ruleRequestColumns,
  ruleRequestFields,
  ruleRequestOf,
  ruleRequestRows,
  eventApis,
} from './shared';

const list = async (req: ListRequest, options?: ApiOptions) =>
  (await listSecRulesetEvents(req, options)).events;

// The series of a behavior, the key of the histogram of the table
const seriesOf = (key: number) =>
  key === RuleBehavior.RULE_BEHAVIOR_DENY
    ? 'deny'
    : key === RuleBehavior.RULE_BEHAVIOR_ALLOW
      ? 'allow'
      : key === RuleBehavior.RULE_BEHAVIOR_LOG
        ? 'log'
        : 'other';

// The behaviors a condition can be on
const BEHAVIORS = [
  RuleBehavior.RULE_BEHAVIOR_DENY,
  RuleBehavior.RULE_BEHAVIOR_ALLOW,
  RuleBehavior.RULE_BEHAVIOR_LOG,
];

const distinct = (values: string[]) => [...new Set(values)];

/** The explorer of the ruleset (OWASP CRS) matches */
export function useRulesetConfig(): EventConfig<SecRulesetEvent> {
  const t = useTranslations('Logs');
  return useMemo(() => {
    const c = columnOf(t);
    const behaviorLabel = (b: RuleBehavior) => t(`series.${seriesOf(b)}`);
    const behaviorBadge = (e: SecRulesetEvent) => (
      <Badge variant={e.behavior === RuleBehavior.RULE_BEHAVIOR_DENY ? 'destructive' : 'secondary'}>
        {behaviorLabel(e.behavior)}
      </Badge>
    );
    return {
      ...eventApis(EventKind.EVENT_KIND_SECRULESET),
      title: t('ruleset.title'),
      subtitle: t('ruleset.subtitle'),
      list,
      idOf: (e) => e.id,
      timeOf: (e) => e.matchedTime,
      columns: [
        {
          id: 'behavior',
          size: 100,
          header: c('behavior'),
          cell: ({ row }) => behaviorBadge(row.original),
        },
        {
          id: 'score',
          size: 70,
          header: () => <div className="text-right">{c('score')}</div>,
          cell: ({ row }) => (
            <div className="text-right font-mono text-xs tabular-nums">
              {row.original.totalScore}
            </div>
          ),
        },
        ...ruleRequestColumns<SecRulesetEvent>(c),
        {
          id: 'rules',
          size: 220,
          header: c('rules'),
          cell: ({ row }) => <MonoCell value={row.original.matchedRuleIds.join(', ')} />,
        },
      ],
      series: [
        {
          id: 'deny',
          label: t('series.deny'),
          color: BEHAVIOR_COLORS[RuleBehavior.RULE_BEHAVIOR_DENY],
        },
        {
          id: 'allow',
          label: t('series.allow'),
          color: BEHAVIOR_COLORS[RuleBehavior.RULE_BEHAVIOR_ALLOW],
        },
        {
          id: 'log',
          label: t('series.log'),
          color: BEHAVIOR_COLORS[RuleBehavior.RULE_BEHAVIOR_LOG],
        },
        { id: 'other', label: t('series.other'), color: STATUS_COLORS.other },
      ],
      seriesOf,
      fields: [
        {
          name: 'matched_rule_ids',
          label: c('rules'),
          type: 'numbers',
        },
        { name: 'severities', label: c('severities'), type: 'list' },
        {
          name: 'behavior',
          label: c('behavior'),
          options: BEHAVIORS.map(String),
          format: (v) => behaviorLabel(Number(v) as RuleBehavior),
        },
        { name: 'total_score', label: c('score'), type: 'number' },
        ...ruleRequestFields(c),
      ],
      requestOf: ruleRequestOf,
      detail: {
        title: (e) => (
          <>
            {behaviorBadge(e)}
            <span className="min-w-0 truncate font-mono text-sm">{e.requestPath}</span>
          </>
        ),
        rows: (e) => [
          [c('behavior'), behaviorLabel(e.behavior)],
          [c('score'), String(e.totalScore)],
          [c('rules'), e.matchedRuleIds.join(', ')],
          [c('severities'), distinct(e.severities).join(', ')],
          ...ruleRequestRows(c, e),
        ],
        // a message per matched rule, in the order of the rules
        sections: (e) => [
          {
            title: t('detail.messages'),
            pairs: e.messages.map((m, i): [string, string] => [
              [e.matchedRuleIds[i], e.severities[i]].filter(Boolean).join(' · ') || String(i + 1),
              m,
            ]),
          },
        ],
        toJSON: (e) => SecRulesetEvent.toJSON(e),
      },
    };
  }, [t]);
}

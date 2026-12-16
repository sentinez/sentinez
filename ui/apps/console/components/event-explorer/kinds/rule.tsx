'use client';

import type { ReactNode } from 'react';

import { Badge } from '@sentinez/ui/components/badge';
import type { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import type { DetailSection, EventConfig } from '../types';
import { STATUS_COLORS } from '../status';
import {
  RuleLinks,
  columnOf,
  ruleRequestColumns,
  ruleRequestFields,
  ruleRequestOf,
  ruleRequestRows,
  eventApis,
  type ColumnKey,
  type LogsTranslator,
  type RuleRequest,
} from './shared';

export type RuleEvent<A extends number> = RuleRequest & {
  id: string;
  action: A;
  messages: string[];
};

export type RuleSpec<T extends RuleEvent<A>, A extends number> = {
  kind: EventKind;
  title: string;
  subtitle: string;
  list: EventConfig<T>['list'];
  // the matched rules: their label, API field, ids and page of the console
  rulesColumn: ColumnKey;
  rulesField: string;
  idsOf: (e: T) => string[];
  ruleHref: (id: string) => string;
  // the actions drawn as a series, the others as `other`
  actions: readonly (readonly [A, string])[];
  actionLabel: (action: A) => string;
  badgeVariant: Record<A, 'default' | 'secondary' | 'destructive' | 'outline'>;
  toJSON: (e: T) => unknown;
  // the detail sections after the messages
  sections?: (e: T) => DetailSection[];
};

/** The explorer of the events of the rules acting on a request */
export function ruleEventConfig<T extends RuleEvent<A>, A extends number>(
  t: LogsTranslator,
  spec: RuleSpec<T, A>,
): EventConfig<T> {
  const c = columnOf(t);
  const { idsOf, ruleHref, actionLabel } = spec;
  const actionBadge = (e: T): ReactNode => (
    <Badge variant={spec.badgeVariant[e.action]}>{actionLabel(e.action)}</Badge>
  );
  // the action is the key of the histogram of a rule table
  const drawn: readonly number[] = spec.actions.map(([a]) => a);
  return {
    ...eventApis(spec.kind),
    title: spec.title,
    subtitle: spec.subtitle,
    list: spec.list,
    idOf: (e) => e.id,
    timeOf: (e) => e.matchedTime,
    columns: [
      {
        id: 'action',
        size: 120,
        header: c('action'),
        cell: ({ row }) => actionBadge(row.original),
      },
      ...ruleRequestColumns<T>(c),
      {
        id: 'rules',
        size: 260,
        header: c(spec.rulesColumn),
        cell: ({ row }) => <RuleLinks ids={idsOf(row.original)} href={ruleHref} />,
      },
    ],
    series: [
      ...spec.actions.map(([a, color]) => ({ id: String(a), label: actionLabel(a), color })),
      { id: 'other', label: t('series.other'), color: STATUS_COLORS.other },
    ],
    seriesOf: (key) => (drawn.includes(key) ? String(key) : 'other'),
    fields: [
      { name: spec.rulesField, label: c(spec.rulesColumn), get: idsOf },
      {
        name: 'action',
        label: c('action'),
        get: (e) => String(e.action),
        format: (v) => actionLabel(Number(v) as A),
      },
      ...ruleRequestFields<T>(c),
    ],
    requestOf: ruleRequestOf,
    text: (e) => [
      e.requestId,
      actionLabel(e.action),
      e.requestDomain,
      e.requestPath,
      e.requestQuery,
      e.requestIp,
      ...idsOf(e),
      ...e.messages,
    ],
    detail: {
      title: (e) => (
        <>
          {actionBadge(e)}
          <span className="min-w-0 truncate font-mono text-sm">{e.requestPath}</span>
        </>
      ),
      rows: (e) => [
        [c('action'), actionLabel(e.action)],
        [c(spec.rulesColumn), <RuleLinks key="rules" ids={idsOf(e)} href={ruleHref} />],
        ...ruleRequestRows(c, e),
      ],
      sections: (e) => [
        {
          title: t('detail.messages'),
          pairs: e.messages.map((m, i): [string, string] => [String(i + 1), m]),
        },
        ...(spec.sections?.(e) ?? []),
      ],
      toJSON: spec.toJSON,
    },
  };
}

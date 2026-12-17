'use client';

import type { ReactNode } from 'react';
import type { ColumnDef } from '@tanstack/react-table';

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

export type RuleEvent = RuleRequest & { id: string };

export type RuleSpec<T extends RuleEvent, A extends number> = {
  kind: EventKind;
  title: string;
  subtitle: string;
  list: EventConfig<T>['list'];
  // the matched rules: their label, API field, ids and page of the console
  rulesColumn: ColumnKey;
  rulesField: string;
  idsOf: (e: T) => string[];
  ruleHref: (id: string) => string;
  // the key of the histogram (the action of a rule, the cache status of a
  // CDN rule...): its API field, its column, and its value of an event
  keyField: string;
  keyColumn: ColumnKey;
  keyOf: (e: T) => A;
  // the keys drawn as a series, the others as `other`
  keys: readonly (readonly [A, string])[];
  keyLabel: (key: A) => string;
  badgeVariant: Record<A, 'default' | 'secondary' | 'destructive' | 'outline'>;
  messagesOf: (e: T) => string[];
  toJSON: (e: T) => unknown;
  // the columns after the matched rules, the rows after them in the detail
  columns?: ColumnDef<T>[];
  rows?: (e: T) => [string, ReactNode][];
  // the detail sections after the messages
  sections?: (e: T) => DetailSection[];
};

/** The explorer of the events of the rules acting on a request */
export function ruleEventConfig<T extends RuleEvent, A extends number>(
  t: LogsTranslator,
  spec: RuleSpec<T, A>,
): EventConfig<T> {
  const c = columnOf(t);
  const { idsOf, ruleHref, keyLabel, keyOf, messagesOf } = spec;
  const keyBadge = (e: T): ReactNode => (
    <Badge variant={spec.badgeVariant[keyOf(e)]}>{keyLabel(keyOf(e))}</Badge>
  );
  // the key of the histogram of a rule table
  const drawn: readonly number[] = spec.keys.map(([k]) => k);
  return {
    ...eventApis(spec.kind),
    title: spec.title,
    subtitle: spec.subtitle,
    list: spec.list,
    idOf: (e) => e.id,
    timeOf: (e) => e.matchedTime,
    columns: [
      {
        id: spec.keyColumn,
        size: 120,
        header: c(spec.keyColumn),
        cell: ({ row }) => keyBadge(row.original),
      },
      ...ruleRequestColumns<T>(c),
      {
        id: 'rules',
        size: 260,
        header: c(spec.rulesColumn),
        cell: ({ row }) => <RuleLinks ids={idsOf(row.original)} href={ruleHref} />,
      },
      ...(spec.columns ?? []),
    ],
    series: [
      ...spec.keys.map(([k, color]) => ({ id: String(k), label: keyLabel(k), color })),
      { id: 'other', label: t('series.other'), color: STATUS_COLORS.other },
    ],
    seriesOf: (key) => (drawn.includes(key) ? String(key) : 'other'),
    fields: [
      { name: spec.rulesField, label: c(spec.rulesColumn), get: idsOf },
      {
        name: spec.keyField,
        label: c(spec.keyColumn),
        get: (e) => String(keyOf(e)),
        format: (v) => keyLabel(Number(v) as A),
      },
      ...ruleRequestFields<T>(c),
    ],
    requestOf: ruleRequestOf,
    text: (e) => [
      e.requestId,
      keyLabel(keyOf(e)),
      e.requestDomain,
      e.requestPath,
      e.requestQuery,
      e.requestIp,
      ...idsOf(e),
      ...messagesOf(e),
    ],
    detail: {
      title: (e) => (
        <>
          {keyBadge(e)}
          <span className="min-w-0 truncate font-mono text-sm">{e.requestPath}</span>
        </>
      ),
      rows: (e) => [
        [c(spec.keyColumn), keyLabel(keyOf(e))],
        [c(spec.rulesColumn), <RuleLinks key="rules" ids={idsOf(e)} href={ruleHref} />],
        ...(spec.rows?.(e) ?? []),
        ...ruleRequestRows(c, e),
      ],
      sections: (e) => [
        {
          title: t('detail.messages'),
          pairs: messagesOf(e).map((m, i): [string, string] => [String(i + 1), m]),
        },
        ...(spec.sections?.(e) ?? []),
      ],
      toJSON: spec.toJSON,
    },
  };
}

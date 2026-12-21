'use client';

import type { ReactNode } from 'react';
import { useTranslations } from 'next-intl';
import type { ColumnDef } from '@tanstack/react-table';

import { cn } from '@sentinez/ui/lib/utils';
import type messages from '@/messages/en.json';
import { RowLink } from '../request-link';
import { STATUS_CLASSES, STATUS_COLORS } from '../status';
import type { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import { getEventHistogram, getEventTopValues, type ApiOptions } from '@/lib/api/analytic';
import type {
  EventConfig,
  FieldDef,
  HistogramRequest,
  RequestRef,
  SeriesDef,
  TopValuesRequest,
} from '../types';

export type LogsTranslator = ReturnType<typeof useTranslations<'Logs'>>;
export type ColumnKey = keyof (typeof messages)['Logs']['column'];

type EventApis = Pick<EventConfig<unknown>, 'histogram' | 'topValues'>;

// One per kind: the explorer refetches when its fetchers change
const _eventApis = new Map<EventKind, EventApis>();

// The histogram and top values of the events of kind, the same functions
// on every call
export const eventApis = (kind: EventKind): EventApis => {
  let apis = _eventApis.get(kind);
  if (!apis) {
    apis = {
      histogram: (req: HistogramRequest, options?: ApiOptions) =>
        getEventHistogram({ ...req, kind }, options),
      topValues: (req: TopValuesRequest, options?: ApiOptions) =>
        getEventTopValues({ ...req, kind }, options),
    };
    _eventApis.set(kind, apis);
  }
  return apis;
};

// The label of a column of the Logs messages
export const columnOf = (t: LogsTranslator) => (key: ColumnKey) => t(`column.${key}`);

// The series of the histograms keyed by an http status: one per class
export const statusSeries = (t: LogsTranslator): SeriesDef[] =>
  STATUS_CLASSES.map((id) => ({
    id,
    label: t(`series.${id}`),
    color: STATUS_COLORS[id],
  }));

/** A cell of monospace text, truncated */
export function MonoCell({
  value,
  muted = false,
  title = value,
}: {
  value: string;
  muted?: boolean;
  /** The tooltip, the value itself by default */
  title?: string;
}) {
  return (
    <div
      className={cn('truncate font-mono text-xs', muted && 'text-muted-foreground')}
      title={title}
    >
      {value || '—'}
    </div>
  );
}

/** The host and path of a request, its query muted */
export function PathCell({ host, path, query }: { host?: string; path: string; query?: string }) {
  const full = `${host ?? ''}${path}${query ? `?${query}` : ''}`;
  return (
    <div className="truncate font-mono text-xs" title={full}>
      {host && <span className="text-muted-foreground">{host}</span>}
      {path}
      {query && <span className="text-muted-foreground">?{query}</span>}
    </div>
  );
}

/**
 * Links to the rules of ids, the page of each under the security section
 * of the domain (`sec-rule` or `sec-rate-limit`); a click does not open the
 * row it is in.
 */
export function RuleLinks({
  ids,
  href,
  compact = false,
}: {
  ids: string[];
  href: (id: string) => string;
  /** One line, for a table cell: the first rule and the count of the others (all in the tooltip) */
  compact?: boolean;
}) {
  if (ids.length === 0) return <span>—</span>;
  const shown = compact ? ids.slice(0, 1) : ids;
  return (
    <span
      className={cn('flex min-w-0 gap-x-2', compact ? 'items-center' : 'flex-wrap')}
      title={compact && ids.length > 1 ? ids.join('\n') : undefined}
    >
      {shown.map((id) => (
        <RowLink key={id} href={href(id)} className="truncate">
          {id}
        </RowLink>
      ))}
      {compact && ids.length > 1 && (
        <span className="shrink-0 text-xs text-muted-foreground">+{ids.length - 1}</span>
      )}
    </span>
  );
}

// The values of a field holding one value, none when it is empty
export const listOf = (v: string): string[] => (v ? [v] : []);

// RuleRequest the fields of the request a rule event (SecRuleEvent,
// SecRulesetEvent) carries
export type RuleRequest = {
  requestId: string;
  requestIp: string;
  requestDomain: string;
  requestScheme: string;
  requestPath: string;
  requestQuery: string;
  matchedTime: number;
};

type ColumnOf = ReturnType<typeof columnOf>;

// The columns of the request of a rule event: its path, its client ip
export const ruleRequestColumns = <T extends RuleRequest>(c: ColumnOf): ColumnDef<T>[] => [
  {
    id: 'path',
    size: 0,
    header: c('path'),
    cell: ({ row }) => (
      <PathCell
        host={row.original.requestDomain}
        path={row.original.requestPath}
        query={row.original.requestQuery}
      />
    ),
  },
  {
    id: 'clientIp',
    size: 140,
    header: c('clientIp'),
    cell: ({ row }) => <MonoCell value={row.original.requestIp} />,
  },
];

// The fields of the request of a rule event
export const ruleRequestFields = (c: ColumnOf): FieldDef[] => [
  { name: 'request_ip', label: c('clientIp'), type: 'ip' },
  { name: 'request_domain', label: c('domain') },
  { name: 'request_path', label: c('path') },
];

// The detail rows of the request of a rule event
export const ruleRequestRows = (c: ColumnOf, e: RuleRequest): [string, ReactNode][] => [
  [c('domain'), e.requestDomain],
  [c('scheme'), e.requestScheme],
  [c('path'), e.requestPath],
  [c('query'), e.requestQuery],
  [c('clientIp'), e.requestIp],
];

// The request a rule event is about
export const ruleRequestOf = (e: RuleRequest): RequestRef => ({
  id: e.requestId,
  time: e.matchedTime,
});

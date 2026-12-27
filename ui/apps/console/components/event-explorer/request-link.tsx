'use client';

import type { ComponentProps } from 'react';
import { HoverLink, LINK_CLASS } from '@/components/hover-link';
import { useTranslations } from 'next-intl';
import { ArrowUpRight } from 'lucide-react';

import { cn } from '@sentinez/ui/lib/utils';
import { useDomain } from '@/hooks/use-domain';
import type { QuickRange } from '@/lib/time-range';
import { filterParam, type FieldFilter, type RequestRef } from './types';

// The query params of the ingress page opening a request (see the focus
// of EventExplorer)
export const REQUEST_PARAM = 'request';
export const AT_PARAM = 'at';

// The ingress page of the domain, opened on the request of ref
export function requestHref(domain: string, ref: RequestRef): string {
  const params = new URLSearchParams({ [REQUEST_PARAM]: ref.id, [AT_PARAM]: String(ref.time) });
  return `/d/console/${domain}/analytic/logs/ingress?${params}`;
}

// The query params of a log page opening it on a condition (filterParam) and a
// quick range
export const FILTER_PARAM = 'filter';
export const RANGE_PARAM = 'range';

// The log page of a kind of events of the domain, over range, on those filter
// keeps
export function eventsHref(
  domain: string,
  logs: string,
  range: QuickRange,
  filter?: FieldFilter,
): string {
  const params = new URLSearchParams({
    [RANGE_PARAM]: range,
    ...(filter && { [FILTER_PARAM]: filterParam(filter) }),
  });
  return `/d/console/${domain}/analytic/logs/${logs}?${params}`;
}

/**
 * A link to the request an event is about, on the ingress page: its id, or
 * an icon only in a table; a click does not open the row it is in.
 */
export function RequestLink({
  request,
  iconOnly = false,
}: {
  request: RequestRef;
  iconOnly?: boolean;
}) {
  const t = useTranslations('Explorer');
  const domain = useDomain();
  return (
    <RowLink
      href={requestHref(domain, request)}
      title={t('viewRequest')}
      aria-label={iconOnly ? t('viewRequest') : undefined}
      className="inline-flex min-w-0 items-center gap-1"
    >
      {!iconOnly && <span className="truncate">{request.id}</span>}
      <ArrowUpRight className="size-3.5 shrink-0" />
    </RowLink>
  );
}

/** A link in a row of the table: a click on it does not open the row */
export function RowLink({ className, ...props }: ComponentProps<typeof HoverLink>) {
  return (
    <HoverLink
      {...props}
      className={cn('font-mono text-xs', LINK_CLASS, className)}
      onClick={(e) => e.stopPropagation()}
    />
  );
}

'use client';

import { createContext, memo, useContext, useMemo } from 'react';
import type { ColumnDef } from '@tanstack/react-table';
import { useTranslations } from 'next-intl';

import { ChartFrame } from '@/components/chart-frame';
import { eventsHref } from '@/components/event-explorer/request-link';
import { Sparkline, SparklineTooltip } from '@/components/sparkline';
import { useDomain } from '@/hooks/use-domain';
import type { RuleActivities, RuleActivity, RuleEvents } from '@/hooks/use-rule-activity';
import { CHART_COLORS, seriesConfig } from '@/lib/chart';
import { Link } from '@/lib/navigation';

// As tall as the menu button of the row (LIST_ROW_CLASS), which it does not grow
const HEIGHT = 'h-8';

/**
 * The activity of the rules of a list. A context, not an argument of the
 * columns: other columns would draw every cell, and chart, from scratch
 */
export const RuleActivityContext = createContext<RuleActivities>(new Map());

// Drawn again only for other data: a list has many of them
const Chart = memo(function Chart({ points }: { points: RuleActivity }) {
  const t = useTranslations('Common');
  const label = t('matches');
  const config = useMemo(
    () => seriesConfig([{ id: 'matches', label, color: CHART_COLORS[3] }]),
    [label],
  );
  return (
    <Sparkline
      data={points}
      dataKey="matches"
      className={HEIGHT}
      config={config}
      tooltip={<SparklineTooltip dataKey="matches" label={label} />}
    />
  );
});

/**
 * What a rule matched over the last 24 hours; a click opens the logs of its
 * kind of events, on those of the rule and the same hours
 */
function RuleActivityCell({ id, events }: { id: string; events: RuleEvents }) {
  const t = useTranslations('Common');
  const domain = useDomain();
  const activity = useContext(RuleActivityContext).get(id);

  if (activity === null || activity?.length === 0) {
    return (
      <span className="text-xs text-muted-foreground">
        {t(activity ? 'noActivity' : 'activityFailed')}
      </span>
    );
  }
  const filter = events.field ? { field: events.field, value: id } : undefined;
  return (
    <Link
      href={eventsHref(domain, events.logs, 'last24h', filter)}
      // a list has many of them
      prefetch={false}
      aria-label={t('viewLogs')}
      className="block rounded-md"
    >
      <ChartFrame className={HEIGHT}>{activity && <Chart points={activity} />}</ChartFrame>
    </Link>
  );
}

/** The column of the activity of the rules, in a RuleActivityContext */
export function activityColumn<R extends { id: string }>(
  tc: ReturnType<typeof useTranslations<'Common'>>,
  events: RuleEvents,
): ColumnDef<R> {
  return {
    id: 'activity',
    size: 200,
    enableSorting: false,
    meta: { label: tc('activity24h') },
    header: () => <div>{tc('activity24h')}</div>,
    cell: ({ row }) => <RuleActivityCell id={row.original.id} events={events} />,
  };
}

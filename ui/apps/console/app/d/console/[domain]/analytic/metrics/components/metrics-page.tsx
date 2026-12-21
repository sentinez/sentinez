'use client';

import { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import { useTranslations } from 'next-intl';

import { ChartPanel } from '@/components/dashboard/chart-panel';
import { byStatusClass } from '@/components/dashboard/chart-series';
import { widthClassOf } from '@/components/dashboard/chart-model';
import type { ChartRange } from '@/components/dashboard/use-chart';
import { TimeRangePicker } from '@/components/event-explorer/time-range-picker';
import {
  PageLayout,
  PageLayoutContent,
  PageLayoutHeader,
  PageLayoutToolbar,
} from '@/components/page-layout';
import { RefreshButton } from '@/components/refresh-button';
import { useResourceId } from '@/hooks/use-resource-id';
import { chartIntervalOf, resolutionOf, windowOf, zoomOf, type TimeRange } from '@/lib/time-range';
import type { Card, MessageKey } from './cards';
import { PeakCard } from './peak-card';

interface Props {
  title: MessageKey;
  subtitle: MessageKey;
  /** The numbers, in one row */
  stats: Card[];
  /** The charts, on 12 columns */
  panels: Card[];
}

/**
 * The metrics page of a kind of events: its cards over a time range, in
 * narrow buckets to show the peaks. stats and panels are constants of the
 * page, the charts keeping their queries.
 */
export function MetricsPage({ title, subtitle, stats, panels }: Props) {
  const t = useTranslations('Metrics');
  const { resourceId } = useResourceId();
  const [range, setRange] = useState<TimeRange>({ quick: 'last24h' });
  // When the range was picked or refreshed: a quick range ends then
  const [now, setNow] = useState(() => Date.now());
  // The tooltips of the charts of the page show at the same time
  const syncId = useId();

  const chartRange = useMemo<ChartRange>(() => {
    const resolution = resolutionOf(range, now);
    const interval = chartIntervalOf(resolution);
    return { ...windowOf(range, now), resolution, interval, key: now };
  }, [range, now]);
  const pickRange = useCallback((next: TimeRange) => {
    setRange(next);
    setNow(Date.now());
  }, []);
  // stable, whatever the range: a drag zooms into the range it was drawn of
  const shownRange = useRef(chartRange);
  useEffect(() => {
    shownRange.current = chartRange;
  }, [chartRange]);
  const zoom = useCallback(
    (from: number, to: number) => {
      const { resolution, ...loaded } = shownRange.current;
      pickRange(zoomOf(resolution, from, to, loaded));
    },
    [pickRange],
  );

  // The lines of the panels, named once per language: the charts keep them
  const lineSets = useMemo(
    () =>
      new Map(
        panels.flatMap((card) =>
          'series' in card && card.series
            ? [[card.title, card.series.map((s) => ({ ...s, name: t(s.name) }))] as const]
            : [],
        ),
      ),
    [t, panels],
  );

  const cardOf = (item: Card, inRow = false) =>
    'query' in item ? (
      <PeakCard
        key={item.title}
        title={t(item.title)}
        query={item.query}
        resourceId={resourceId}
        range={chartRange}
        className={inRow ? undefined : widthClassOf(item.width)}
      />
    ) : (
      <ChartPanel
        key={item.panel.id}
        panel={{ ...item.panel, title: t(item.title) }}
        resourceId={resourceId}
        range={chartRange}
        onSelectRange={zoom}
        syncId={syncId}
        className={inRow ? undefined : widthClassOf(item.panel.width)}
        transform={item.panel.query?.groupBy === 'status' ? byStatusClass : undefined}
        series={lineSets.get(item.title)}
      />
    );

  return (
    <PageLayout>
      <PageLayoutHeader title={t(title)} subtitle={t(subtitle)} />
      <PageLayoutContent size="full">
        <div className="w-full">
          <PageLayoutToolbar>
            <div className="ml-auto flex min-w-0 items-center gap-2">
              <TimeRangePicker value={range} onChange={pickRange} />
              <RefreshButton onRefresh={() => setNow(Date.now())} />
            </div>
          </PageLayoutToolbar>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-12">
            <div className="grid grid-cols-2 gap-4 md:col-span-12 md:grid-cols-6">
              {stats.map((item) => cardOf(item, true))}
            </div>
            {panels.map((item) => cardOf(item))}
          </div>
        </div>
      </PageLayoutContent>
    </PageLayout>
  );
}

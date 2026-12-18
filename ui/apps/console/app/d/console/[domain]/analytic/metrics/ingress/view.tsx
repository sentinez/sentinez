'use client';

import { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import { useTranslations } from 'next-intl';

import { cn } from '@sentinez/ui/lib/utils';
import {
  ChartHeight,
  ChartMetric,
  ChartPanel as Panel,
  ChartQuery,
  ChartType,
} from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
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
import type messages from '@/messages/en.json';
import { PeakCard } from '../components/peak-card';

// The messages that name a panel or one of its lines
type Title = Exclude<
  keyof (typeof messages)['Metrics'],
  'title' | 'subtitle' | 'perSecond' | 'perMinute' | 'peakAt'
>;
// A line of a panel of several queries
type Line = { name: Title; query: ChartQuery };

const { CHART_TYPE_STAT: STAT, CHART_TYPE_LINE: LINE } = ChartType;
const HBAR = ChartType.CHART_TYPE_BAR_HORIZONTAL;
const PERCENT = ChartType.CHART_TYPE_AREA_PERCENT;
const DURATION = 'duration_micros';

// The query of the ingress events
const ingress = (query: Partial<ChartQuery>) =>
  ChartQuery.fromPartial({ kind: EventKind.EVENT_KIND_HTTP_INGRESS, limit: 5, ...query });

// A panel of the page: a query of the ingress events, or the lines of several
const panel = (
  title: Title,
  type: ChartType,
  width: number,
  query: Partial<ChartQuery>,
  height = ChartHeight.CHART_HEIGHT_MEDIUM,
  series?: Line[],
) => ({
  title,
  series,
  panel: Panel.fromPartial({
    id: title,
    type,
    width,
    height,
    query: ingress(query),
  }),
});

// The count whose busiest bucket is the peak
const COUNT = ChartQuery.fromPartial({
  kind: EventKind.EVENT_KIND_HTTP_INGRESS,
  metric: ChartMetric.CHART_METRIC_COUNT,
});

// A panel of one line per query: the first is that of the panel
const lines = (title: Title, width: number, series: [Title, Partial<ChartQuery>][]) =>
  panel(
    title,
    LINE,
    width,
    series[0]?.[1] ?? {},
    ChartHeight.CHART_HEIGHT_MEDIUM,
    series.map(([name, query]) => ({ name, query: ingress(query) })),
  );

const SMALL = ChartHeight.CHART_HEIGHT_SMALL;
const SUM = ChartMetric.CHART_METRIC_SUM;

// The card of the peak of COUNT
const peak = (title: Title, width: number) => ({ title, width, query: COUNT });

type Card = ReturnType<typeof panel> | ReturnType<typeof peak>;

// The cards stacked in one column, as high together as the chart beside
const stack = (width: number, items: Card[]) => ({ width, stack: items });

// The classes of a card of a stack: it shares the height of the column
const STACKED = 'md:flex-1';
const STACKED_CHART = 'md:h-auto md:min-h-0 md:flex-1';

// The charts of the page, in their order on rows of 12 columns: a chart over
// time, the number of it beside
const PANELS = [
  panel('requestsByMethod', LINE, 12, {
    metric: ChartMetric.CHART_METRIC_COUNT,
    groupBy: 'method',
  }),
  // every code, folded into its class (byStatusClass)
  panel('requestsByStatus', LINE, 9, {
    metric: ChartMetric.CHART_METRIC_COUNT,
    groupBy: 'status',
    limit: 10,
  }),
  stack(3, [
    panel('requests', STAT, 3, { metric: ChartMetric.CHART_METRIC_COUNT }, SMALL),
    peak('peakRequests', 3),
  ]),
  lines('bandwidth', 9, [
    ['bytesOut', { metric: SUM, field: 'response_bytes' }],
    ['bytesIn', { metric: SUM, field: 'request_bytes' }],
  ]),
  stack(3, [
    panel('bandwidthOut', STAT, 3, { metric: SUM, field: 'response_bytes' }, SMALL),
    panel('bandwidthIn', STAT, 3, { metric: SUM, field: 'request_bytes' }, SMALL),
  ]),
  lines('duration', 9, [
    ['p50', { metric: ChartMetric.CHART_METRIC_P50, field: DURATION }],
    ['p95', { metric: ChartMetric.CHART_METRIC_P95, field: DURATION }],
    ['p99', { metric: ChartMetric.CHART_METRIC_P99, field: DURATION }],
  ]),
  stack(3, [
    panel('p95Duration', STAT, 3, { metric: ChartMetric.CHART_METRIC_P95, field: DURATION }, SMALL),
    panel('p99Duration', STAT, 3, { metric: ChartMetric.CHART_METRIC_P99, field: DURATION }, SMALL),
  ]),
  panel('protocolShare', PERCENT, 12, {
    metric: ChartMetric.CHART_METRIC_COUNT,
    groupBy: 'protocol',
  }),
  panel('countryShare', PERCENT, 12, {
    metric: ChartMetric.CHART_METRIC_COUNT,
    groupBy: 'country',
  }),
  panel('slowPaths', HBAR, 6, {
    metric: ChartMetric.CHART_METRIC_P95,
    field: DURATION,
    groupBy: 'path',
  }),
  panel('heavyPaths', HBAR, 6, {
    metric: SUM,
    field: 'response_bytes',
    groupBy: 'path',
  }),
];

export default function View() {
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
        PANELS.flatMap((item) => ('stack' in item ? item.stack : [item])).flatMap((card) =>
          'series' in card && card.series
            ? [[card.title, card.series.map((s) => ({ ...s, name: t(s.name) }))] as const]
            : [],
        ),
      ),
    [t],
  );

  // A card, or one of a stack (stacked) sharing the height of its column
  const cardOf = (item: Card, stacked = false) =>
    'query' in item ? (
      <PeakCard
        key={item.title}
        title={t(item.title)}
        query={item.query}
        resourceId={resourceId}
        range={chartRange}
        className={stacked ? STACKED : widthClassOf(item.width)}
        chartClassName={stacked ? STACKED_CHART : undefined}
      />
    ) : (
      <ChartPanel
        key={item.panel.id}
        panel={{ ...item.panel, title: t(item.title) }}
        resourceId={resourceId}
        range={chartRange}
        onSelectRange={zoom}
        syncId={syncId}
        className={stacked ? STACKED : widthClassOf(item.panel.width)}
        chartClassName={stacked ? STACKED_CHART : undefined}
        transform={item.title === 'requestsByStatus' ? byStatusClass : undefined}
        series={lineSets.get(item.title)}
      />
    );

  const itemOf = (item: (typeof PANELS)[number]) =>
    'stack' in item ? (
      <div
        key={item.stack.map((s) => s.title).join()}
        className={cn('flex min-w-0 flex-col gap-4', widthClassOf(item.width))}
      >
        {item.stack.map((s) => cardOf(s, true))}
      </div>
    ) : (
      cardOf(item)
    );

  return (
    <PageLayout>
      <PageLayoutHeader title={t('title')} subtitle={t('subtitle')} />
      <PageLayoutContent size="full">
        <div className="w-full">
          <PageLayoutToolbar>
            <div className="ml-auto flex min-w-0 items-center gap-2">
              <TimeRangePicker value={range} onChange={pickRange} />
              <RefreshButton onRefresh={() => setNow(Date.now())} />
            </div>
          </PageLayoutToolbar>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-12">{PANELS.map(itemOf)}</div>
        </div>
      </PageLayoutContent>
    </PageLayout>
  );
}

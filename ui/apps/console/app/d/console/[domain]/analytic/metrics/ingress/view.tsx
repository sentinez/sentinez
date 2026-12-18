'use client';

import { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import { useTranslations } from 'next-intl';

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

type Title = Exclude<
  keyof (typeof messages)['Metrics'],
  'title' | 'subtitle' | 'perSecond' | 'perMinute' | 'peakAt'
>;

const { CHART_TYPE_STAT: STAT, CHART_TYPE_LINE: LINE, CHART_TYPE_AREA: AREA } = ChartType;
const HBAR = ChartType.CHART_TYPE_BAR_HORIZONTAL;
const PERCENT = ChartType.CHART_TYPE_AREA_PERCENT;
const DURATION = 'duration_micros';

// A panel of the page: a query of the ingress events
const panel = (
  title: Title,
  type: ChartType,
  width: number,
  query: Partial<ChartQuery>,
  height = ChartHeight.CHART_HEIGHT_MEDIUM,
) => ({
  title,
  panel: Panel.fromPartial({
    id: title,
    type,
    width,
    height,
    query: { kind: EventKind.EVENT_KIND_HTTP_INGRESS, limit: 5, ...query },
  }),
});

const SMALL = ChartHeight.CHART_HEIGHT_SMALL;

// The count whose busiest bucket is the peak
const COUNT = ChartQuery.fromPartial({
  kind: EventKind.EVENT_KIND_HTTP_INGRESS,
  metric: ChartMetric.CHART_METRIC_COUNT,
});

// The card of the peak of COUNT
const peak = (title: Title, width: number) => ({ title, width, query: COUNT });

// The charts of the page, in their order on rows of 12 columns
const PANELS = [
  panel('requests', STAT, 3, { metric: ChartMetric.CHART_METRIC_COUNT }, SMALL),
  peak('peakRequests', 3),
  panel(
    'bandwidthOut',
    STAT,
    3,
    { metric: ChartMetric.CHART_METRIC_SUM, field: 'response_bytes' },
    SMALL,
  ),
  panel('p95Duration', STAT, 3, { metric: ChartMetric.CHART_METRIC_P95, field: DURATION }, SMALL),
  // every code, folded into its class (byStatusClass)
  panel('requestsByStatus', LINE, 12, {
    metric: ChartMetric.CHART_METRIC_COUNT,
    groupBy: 'status',
    limit: 10,
  }),
  panel('protocolShare', PERCENT, 6, {
    metric: ChartMetric.CHART_METRIC_COUNT,
    groupBy: 'protocol',
  }),
  panel('countryShare', PERCENT, 6, { metric: ChartMetric.CHART_METRIC_COUNT, groupBy: 'country' }),
  panel('bytesOut', AREA, 6, { metric: ChartMetric.CHART_METRIC_SUM, field: 'response_bytes' }),
  panel('bytesIn', AREA, 6, { metric: ChartMetric.CHART_METRIC_SUM, field: 'request_bytes' }),
  panel('p50', LINE, 4, { metric: ChartMetric.CHART_METRIC_P50, field: DURATION }),
  panel('p95', LINE, 4, { metric: ChartMetric.CHART_METRIC_P95, field: DURATION }),
  panel('p99', LINE, 4, { metric: ChartMetric.CHART_METRIC_P99, field: DURATION }),
  panel('slowPaths', HBAR, 6, {
    metric: ChartMetric.CHART_METRIC_P95,
    field: DURATION,
    groupBy: 'path',
  }),
  panel('heavyPaths', HBAR, 6, {
    metric: ChartMetric.CHART_METRIC_SUM,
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

  const itemOf = (item: (typeof PANELS)[number]) =>
    'query' in item ? (
      <PeakCard
        key={item.title}
        title={t(item.title)}
        query={item.query}
        resourceId={resourceId}
        range={chartRange}
        className={widthClassOf(item.width)}
      />
    ) : (
      <ChartPanel
        key={item.panel.id}
        panel={{ ...item.panel, title: t(item.title) }}
        resourceId={resourceId}
        range={chartRange}
        onSelectRange={zoom}
        syncId={syncId}
        className={widthClassOf(item.panel.width)}
        transform={item.title === 'requestsByStatus' ? byStatusClass : undefined}
      />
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

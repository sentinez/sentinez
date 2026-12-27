'use client';

import { useMemo } from 'react';
import { useFormatter } from 'next-intl';
import { Bar, BarChart, BarStack, CartesianGrid, Cell, XAxis, YAxis } from 'recharts';

import { ChartContainer, ChartTooltip } from '@sentinez/ui/components/chart';
import { cn } from '@sentinez/ui/lib/utils';
import type { HistogramPoint } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import type { HistogramResolution } from '@sentinez/proto/sentinez/types/v1/known';
import { compactNumber } from '@/lib/number';
import { ChartReveal } from '@/components/chart-reveal';
import { CompactTooltipContent } from '@/components/chart-tooltip';
import {
  BAR,
  BAR_CURSOR,
  BAR_RADIUS,
  CHART_MARGIN,
  DIMMED_OPACITY,
  FILL_CLASS,
  GRID,
  HISTOGRAM_BAR_GAP,
  LEGEND_CLASS,
  LEGEND_SWATCH,
  X_AXIS,
  Y_AXIS,
  seriesConfig,
  TOOLTIP,
} from '@/lib/chart';
import { useRangeDrag } from '@/components/range-drag';
import { DATE_TIME_ZONE, tickFormatOf } from '@/lib/time-range';
import type { SeriesDef } from './types';

// Bucket the events of the bucket starting at time (millis), per series
export type Bucket = { time: number; total: number; [series: string]: number };

// The buckets of the points of a histogram, oldest first: the totals of
// every resource and key summed per series
export function bucketsOf(points: HistogramPoint[], seriesOf: (key: number) => string): Bucket[] {
  const buckets = new Map<number, Bucket>();
  for (const p of points) {
    const time = p.time?.getTime() ?? 0;
    const bucket = buckets.get(time) ?? { time, total: 0 };
    // an empty bucket has a point of total 0
    if (p.total > 0) {
      const series = seriesOf(p.key);
      bucket[series] = (bucket[series] ?? 0) + p.total;
      bucket.total += p.total;
    }
    buckets.set(time, bucket);
  }
  return [...buckets.values()].sort((a, b) => a.time - b.time);
}

// Only the series with events get bars, so the legend stays short
const shownOf = (data: Bucket[], series: SeriesDef[]) =>
  series.filter((s) => data.some((d) => (d[s.id] ?? 0) > 0));

/**
 * The legend of an EventHistogram, none for a single series; out of the chart,
 * which keeps all its height for the bars
 */
export function HistogramLegend({ data, series }: Pick<Props, 'data' | 'series'>) {
  const shown = shownOf(data, series);
  if (shown.length < 2) return null;
  return (
    <div className={cn('flex min-w-0 text-xs', LEGEND_CLASS)}>
      {shown.map((s) => (
        <div key={s.id} className="flex items-center gap-1.5">
          <span className={LEGEND_SWATCH} style={{ backgroundColor: s.color }} />
          {s.label}
        </div>
      ))}
    </div>
  );
}

interface Props {
  data: Bucket[];
  series: SeriesDef[];
  resolution: HistogramResolution;
  /** The width of a bucket, in millis */
  bucketMillis: number;
  /** The start of the selected bucket, its bar highlighted */
  selected?: number;
  /** A click on a bar: the start of its bucket */
  onSelect: (time: number) => void;
  /** A drag over bars: the range it went over, to the second */
  onSelectRange: (from: number, to: number) => void;
}

/**
 * Stacked bars of the events per bucket and series (Kibana Discover): a
 * click on a bar selects its bucket, a drag zooms the time range to the
 * time it went over, to the second, however wide the buckets. As tall as its
 * box.
 */
export function EventHistogram({
  data,
  series,
  resolution,
  bucketMillis,
  selected,
  onSelect,
  onSelectRange,
}: Props) {
  const format = useFormatter();
  const drag = useRangeDrag({ data, bucketMillis, band: true, onSelect, onSelectRange });
  const config = useMemo(() => seriesConfig(series), [series]);
  // The bars, axes and legend: kept while the page renders again
  const content = useMemo(() => {
    const tickFormat = tickFormatOf(bucketMillis, resolution);
    const tickOf = (time: number) => format.dateTime(new Date(time), tickFormat);
    const labelOf = (_: unknown, payload: readonly { payload?: Bucket }[]) => {
      const time = payload?.[0]?.payload?.time;
      return time ? format.dateTime(new Date(time), DATE_TIME_ZONE) : '';
    };
    const shown = shownOf(data, series);
    return (
      <>
        <CartesianGrid {...GRID} />
        <XAxis {...X_AXIS} tickFormatter={tickOf} />
        {/* every count: recharts would drop some in a chart this low */}
        <YAxis {...Y_AXIS} interval={0} tickFormatter={compactNumber} />
        <ChartTooltip
          {...TOOLTIP}
          cursor={BAR_CURSOR}
          content={<CompactTooltipContent config={config} labelFormatter={labelOf} />}
        />
        {/* rounds the top of a bar, whichever series ends it */}
        <BarStack radius={BAR_RADIUS}>
          {shown.map((s) => (
            <Bar
              key={s.id}
              dataKey={s.id}
              fill={`var(--color-${s.id})`}
              className="cursor-pointer"
              {...BAR}
            >
              {data.map((d) => (
                <Cell
                  key={d.time}
                  fillOpacity={selected === undefined || selected === d.time ? 1 : DIMMED_OPACITY}
                />
              ))}
            </Bar>
          ))}
        </BarStack>
      </>
    );
  }, [data, series, selected, bucketMillis, resolution, format, config]);

  return (
    <ChartReveal kind="bar" className="h-full">
      <ChartContainer config={config} className={cn(FILL_CLASS, 'select-none')}>
        <BarChart
          data={data}
          margin={CHART_MARGIN}
          barCategoryGap={HISTOGRAM_BAR_GAP}
          {...drag.props}
        >
          {content}
          {drag.layer}
        </BarChart>
      </ChartContainer>
    </ChartReveal>
  );
}

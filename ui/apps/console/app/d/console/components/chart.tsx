'use client';

import { Area, AreaChart, CartesianGrid, XAxis, YAxis } from 'recharts';

import { ChartContainer, ChartTooltip } from '@sentinez/ui/components/chart';
import { cn } from '@sentinez/ui/lib/utils';
import type { HistogramPoint } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import { useFormatter, useTranslations } from 'next-intl';
import { memo, useMemo } from 'react';
import { compactNumber, peakOf } from '@/lib/number';
import { ChartFrame } from '@/components/chart-frame';
import { ChartReveal } from '@/components/chart-reveal';
import { CompactTooltipContent } from '@/components/chart-tooltip';
import { CompactNumber } from '@/components/compact-number';
import { HOUR_FORMAT, Sparkline, SparklineTooltip } from '@/components/sparkline';
import { CHART_COLORS, GRID, RESOURCE_CHART, SPARKLINE, seriesConfig, TOOLTIP } from '@/lib/chart';

// VisitorBucket the unique visitors of the bucket starting at time (millis)
export type VisitorBucket = { time: number; visitors: number };

// The bucket of a point of the unique visitor histogram
export const bucketOf = (p: HistogramPoint): VisitorBucket => ({
  time: p.time?.getTime() ?? 0,
  visitors: p.total,
});

// The visitors series: the line of the sparkline, the area of the resource
// chart
const VISITOR_AREA = {
  dataKey: 'visitors',
  stroke: 'var(--color-visitors)',
  fill: 'var(--color-visitors)',
} as const;

function useVisitorConfig() {
  const t = useTranslations('Resource');
  return useMemo(
    () => seriesConfig([{ id: 'visitors', label: t('visitors'), color: CHART_COLORS[3] }]),
    [t],
  );
}

// The tooltip label of a bucket: its start, date and time
function useBucketLabel() {
  const format = useFormatter();
  return (_: unknown, payload: readonly { payload?: VisitorBucket }[]) => {
    const time = payload?.[0]?.payload?.time;
    return time ? format.dateTime(new Date(time), { dateStyle: 'short', timeStyle: 'short' }) : '';
  };
}

// As tall as the menu button of a table row (LIST_ROW_CLASS), which it does not
// grow
const VISITORS_HEIGHT = 'h-8';

function VisitorsLine({ data }: { data: VisitorBucket[] }) {
  const t = useTranslations('Domain');
  const tr = useTranslations('Resource');
  const config = useVisitorConfig();
  if (data.length === 0) {
    return (
      <div className={cn(SPARKLINE.boxClassName, VISITORS_HEIGHT, 'text-xs text-muted-foreground')}>
        {t('noVisitorData')}
      </div>
    );
  }

  return (
    <Sparkline
      data={data}
      dataKey="visitors"
      className={VISITORS_HEIGHT}
      config={config}
      tooltip={<SparklineTooltip dataKey="visitors" label={tr('visitors')} />}
    />
  );
}

// Sparkline of the unique visitors of a resource, oldest bucket first; its
// place while data is undefined, as they load. Drawn again only for other data:
// a list has many of them
export const UniqueVisitorChart = memo(function UniqueVisitorChart({
  data,
}: {
  data?: VisitorBucket[];
}) {
  return (
    <ChartFrame className={VISITORS_HEIGHT}>{data && <VisitorsLine data={data} />}</ChartFrame>
  );
});

// ResourceVisitorChart the unique visitors per hour of a resource, oldest
// first, with the unique visitors of the whole range (total: an ip seen in
// several hours counted once) and the busiest hour
export function ResourceVisitorChart({ data, total }: { data: VisitorBucket[]; total: number }) {
  const t = useTranslations('Resource');
  const format = useFormatter();
  const config = useVisitorConfig();
  const bucketLabel = useBucketLabel();
  const hourOf = (time: number) => format.dateTime(new Date(time), HOUR_FORMAT);
  const peak = peakOf(data, (d) => d.visitors);

  return (
    <div className="flex flex-col gap-4">
      <div className="flex gap-8">
        <div>
          <div className="text-sm text-muted-foreground">{t('total24h')}</div>
          <CompactNumber value={total} className="block text-2xl font-bold tabular-nums" />
        </div>
        <div>
          <div className="text-sm text-muted-foreground">{t('peakHour')}</div>
          <div className="text-2xl font-bold tabular-nums">
            {peak ? hourOf(peak.time) : '—'}{' '}
            {peak && (
              <span className="text-sm font-normal text-muted-foreground">
                (<CompactNumber value={peak.visitors} />)
              </span>
            )}
          </div>
        </div>
      </div>
      <ChartReveal>
        <ChartContainer config={config} className={RESOURCE_CHART.className}>
          <AreaChart data={data} margin={RESOURCE_CHART.margin}>
            <CartesianGrid {...GRID} />
            <XAxis {...RESOURCE_CHART.xAxis} tickFormatter={hourOf} />
            <YAxis {...RESOURCE_CHART.yAxis} tickFormatter={compactNumber} />
            <ChartTooltip
              {...TOOLTIP}
              cursor={false}
              content={
                <CompactTooltipContent
                  config={config}
                  indicator="line"
                  labelFormatter={bucketLabel}
                />
              }
            />
            <Area
              {...VISITOR_AREA}
              type={RESOURCE_CHART.curve}
              strokeWidth={RESOURCE_CHART.strokeWidth}
              fillOpacity={RESOURCE_CHART.fillOpacity}
              isAnimationActive={false}
            />
          </AreaChart>
        </ChartContainer>
      </ChartReveal>
    </div>
  );
}

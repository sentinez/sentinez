'use client';

import { useMemo } from 'react';
import { useFormatter, useTranslations } from 'next-intl';

import { Card } from '@sentinez/ui/components/card';
import { cn } from '@sentinez/ui/lib/utils';
import type { ChartQuery } from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import { useChart, type ChartRange } from '@/components/dashboard/use-chart';
import { bucketMillisOf } from '@/lib/api/analytic/common';

interface Props {
  title: string;
  /** A count: its busiest bucket is the peak */
  query: ChartQuery;
  resourceId: string;
  range: ChartRange;
  className?: string;
  /** The classes of the number, over its height */
  chartClassName?: string;
}

/** The busiest bucket of a count over the range, per second, and when it was */
export function PeakCard({ title, query, resourceId, range, className, chartClassName }: Props) {
  const t = useTranslations('Metrics');
  const td = useTranslations('Dashboard');
  const format = useFormatter();
  const lines = useMemo(() => [[query]], [query]);
  const { data, failure } = useChart(lines, true, resourceId, range, true);

  const points = data?.resp.series.flatMap((s) => s.points) ?? [];
  const peak = points.reduce<(typeof points)[number] | undefined>(
    (best, p) => (!p.empty && (!best || p.value > best.value) ? p : best),
    undefined,
  );
  const seconds = data ? bucketMillisOf(data.resolution, data.resp.interval) / 1000 : 1;
  const perSecond = peak ? peak.value / seconds : 0;
  // A quiet peak reads better per minute than as a fraction of a request
  const rate = (value: number, key: 'perSecond' | 'perMinute') =>
    t(key, { value: format.number(value, { maximumFractionDigits: 1 }) });

  return (
    <Card className={cn('min-w-0 gap-2 p-4', className)}>
      <div className="flex h-8 min-w-0 items-center">
        <h3 className="min-w-0 flex-1 truncate text-sm font-medium" title={title}>
          {title}
        </h3>
      </div>
      <div
        className={cn(
          'flex h-36 flex-col items-center justify-center gap-1 max-md:h-24',
          chartClassName,
        )}
      >
        {failure ? (
          <p className="text-sm text-muted-foreground">{td(failure)}</p>
        ) : (
          <>
            <span className="text-center text-4xl font-semibold tracking-tight">
              {!peak
                ? '—'
                : perSecond >= 1
                  ? rate(perSecond, 'perSecond')
                  : rate(perSecond * 60, 'perMinute')}
            </span>
            {peak?.time && (
              <span className="text-xs text-muted-foreground">
                {t('peakAt', {
                  time: format.dateTime(peak.time, { dateStyle: 'short', timeStyle: 'short' }),
                })}
              </span>
            )}
          </>
        )}
      </div>
    </Card>
  );
}

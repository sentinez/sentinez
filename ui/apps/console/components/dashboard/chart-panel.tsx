'use client';

import { useMemo, useRef, type ReactNode } from 'react';
import { LoaderCircleIcon } from 'lucide-react';
import { useTranslations } from 'next-intl';

import { Button } from '@sentinez/ui/components/button';
import { Card } from '@sentinez/ui/components/card';
import { cn } from '@sentinez/ui/lib/utils';
import {
  ChartQuery,
  ChartType,
  type ChartPanel as Panel,
  type QueryChartResponse,
} from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import { useElementWidth } from '@/hooks/use-element-width';
import { useSeen } from '@/hooks/use-seen';
import { ChartFrame } from '@/components/chart-frame';
import { spanOf } from '@/lib/api/analytic';
import { RESIZE_SETTLE_MILLIS } from '@/lib/delays';
import { barIntervalOf } from '@/lib/time-range';
import { panelHeightClassOf, isOverTime } from './chart-model';
import { ChartView } from './chart-view';
import { useChart, type ChartLine, type ChartRange } from './use-chart';
import { useChartLabels } from './use-chart-labels';

// A chart is loaded as its panel comes near the viewport
const NEAR = { rootMargin: '200px' };

interface Props {
  panel: Panel;
  /** The resource of the events, or several together */
  resourceId: string | readonly string[];
  range: ChartRange;
  /** A drag over the chart: the range it went over */
  onSelectRange?: (from: number, to: number) => void;
  /** Before the title: the handle of a drag */
  handle?: ReactNode;
  /** After the title: the actions of the panel */
  actions?: ReactNode;
  className?: string;
  /** The classes of the chart, over its height */
  chartClassName?: string;
  /** The series drawn, made of those of the API, e.g. folded together */
  transform?: (data: QueryChartResponse) => QueryChartResponse;
  /** Under the chart, made of the data it draws */
  footer?: (data: QueryChartResponse) => ReactNode;
  /** A bar chart asks buckets as wide as its width needs (barIntervalOf) */
  fitBars?: boolean;
  /** The charts over time of the same id show their tooltip at the same time */
  syncId?: string;
  /** The lines drawn together, instead of the query of the panel */
  series?: readonly ChartLine[];
  /** What is drawn when the chart has only zeros */
  fallback?: ChartFallback;
}

/** The lines drawn instead of those of a panel, and what each are made of */
export interface ChartFallback {
  lines: readonly (readonly ChartQuery[])[];
  /** Told beside the title: the source of the panel, and that of lines */
  source: string;
  insteadSource: string;
}

/** A panel of a dashboard: its title and chart, loaded once on screen */
export function ChartPanel({
  panel,
  resourceId,
  range,
  onSelectRange,
  handle,
  actions,
  className,
  chartClassName,
  transform,
  footer,
  fitBars = false,
  syncId,
  series,
  fallback,
}: Props) {
  const t = useTranslations('Dashboard');
  const labels = useChartLabels();
  const ref = useRef<HTMLDivElement>(null);
  const seen = useSeen(ref, NEAR);
  const frame = useRef<HTMLDivElement>(null);
  const fitted = fitBars && panel.type === ChartType.CHART_TYPE_BAR;
  // Measured for a fitted chart only, settled as the chart (ChartFrame): a
  // resize loads it again once over
  const width = useElementWidth(fitted ? frame : null, RESIZE_SETTLE_MILLIS);
  const asked = useMemo(() => {
    if (!fitted) return range;
    const span = range.to === undefined ? spanOf(range.resolution) : range.to - range.from;
    return { ...range, interval: barIntervalOf(range.resolution, span, width) };
  }, [fitted, range, width]);
  // A fitted chart waits for its width, not to be loaded twice
  // Stable while `series` is (a page memoizes it): the chart is not drawn again
  const lines = useMemo(
    () => series?.map((s) => s.queries) ?? [[panel.query ?? ChartQuery.fromPartial({})]],
    [series, panel.query],
  );
  const split = !!lines[0]?.[0]?.groupBy;
  const names = useMemo(() => (split ? undefined : series?.map((s) => s.name)), [split, series]);
  const { data, failure, loading, retry } = useChart(
    lines,
    isOverTime(panel.type),
    resourceId,
    asked,
    seen && (!fitted || width > 0),
    fallback?.lines,
  );
  const resp = data?.resp;
  const drawn = useMemo(() => (resp && transform ? transform(resp) : resp), [resp, transform]);
  const title = panel.title || (panel.query ? labels.query(panel.query) : t('untitled'));

  const isStat = panel.type === ChartType.CHART_TYPE_STAT;
  const source = data && fallback && (data.fellBack ? fallback.insteadSource : fallback.source);

  return (
    <Card ref={ref} className={cn('min-w-0 gap-2 p-4', className)}>
      <div className="flex h-8 min-w-0 items-center gap-1">
        {handle}
        <h3 className="min-w-0 flex-1 truncate text-sm font-medium" title={title}>
          {title}
        </h3>
        {/* The chart before stays while the next one loads: only a slow one
            is told, by this */}
        <LoaderCircleIcon
          aria-hidden
          className={cn(
            'size-4 shrink-0 text-muted-foreground opacity-0 transition-opacity duration-200',
            loading && data && 'animate-spin opacity-100 delay-300',
          )}
        />
        {source && !isStat && (
          <span className="shrink-0 text-xs text-muted-foreground">{source}</span>
        )}
        {actions}
      </div>
      <div
        ref={frame}
        className={cn('relative', panelHeightClassOf(panel), chartClassName)}
        aria-busy={loading}
      >
        {failure ? (
          <div className="flex h-full flex-col items-center justify-center gap-2 text-center">
            <p className="text-sm text-muted-foreground">{t(failure)}</p>
            <Button size="sm" variant="outline" onClick={retry}>
              {t('retry')}
            </Button>
          </div>
        ) : (
          <ChartFrame className="h-full">
            {data && (
              <ChartView
                type={panel.type}
                query={data.query}
                data={drawn ?? data.resp}
                resolution={data.resolution}
                onSelectRange={onSelectRange}
                syncId={syncId}
                names={names}
              />
            )}
          </ChartFrame>
        )}
        {/* A small panel has no room beside its title */}
        {source && isStat && (
          <p className="absolute inset-x-0 bottom-0 truncate text-center text-xs text-muted-foreground">
            {source}
          </p>
        )}
      </div>
      {!failure && drawn && footer?.(drawn)}
      {data?.resp.truncated && <p className="text-xs text-muted-foreground">{t('truncated')}</p>}
    </Card>
  );
}

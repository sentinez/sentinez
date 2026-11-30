'use client';

import { useRef, type ReactNode } from 'react';
import { useTranslations } from 'next-intl';

import { Button } from '@sentinez/ui/components/button';
import { Card } from '@sentinez/ui/components/card';
import { Skeleton } from '@sentinez/ui/components/skeleton';
import { cn } from '@sentinez/ui/lib/utils';
import type { ChartPanel as Panel } from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import { heightClassOf, isOverTime } from './chart-model';
import { ChartView } from './chart-view';
import { useChart, useSeen, type ChartRange } from './use-chart';
import { useChartLabels } from './use-chart-labels';

interface Props {
  panel: Panel;
  resourceId: string;
  range: ChartRange;
  /** A drag over the chart: the range it went over */
  onSelectRange?: (from: number, to: number) => void;
  /** Before the title: the handle of a drag */
  handle?: ReactNode;
  /** After the title: the actions of the panel */
  actions?: ReactNode;
  className?: string;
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
}: Props) {
  const t = useTranslations('Dashboard');
  const labels = useChartLabels();
  const ref = useRef<HTMLDivElement>(null);
  const seen = useSeen(ref);
  const overTime = isOverTime(panel.type);
  const { data, failure, loading, retry } = useChart(
    panel.query,
    overTime,
    resourceId,
    range,
    seen,
  );
  const title = panel.title || (panel.query ? labels.query(panel.query) : t('untitled'));
  // The chart of a query of the other shape is not drawn as this type
  const drawn = data?.timeSeries === overTime ? data : null;

  return (
    <Card ref={ref} className={cn('min-w-0 gap-2 p-4', className)}>
      <div className="flex h-8 min-w-0 items-center gap-1">
        {handle}
        <h3 className="min-w-0 flex-1 truncate text-sm font-medium" title={title}>
          {title}
        </h3>
        {actions}
      </div>
      <div className={heightClassOf(panel.height)} aria-busy={loading}>
        {failure ? (
          <div className="flex h-full flex-col items-center justify-center gap-2 text-center">
            <p className="text-sm text-muted-foreground">{t(failure)}</p>
            <Button size="sm" variant="outline" onClick={retry}>
              {t('retry')}
            </Button>
          </div>
        ) : drawn ? (
          <div className={cn('h-full transition-opacity', loading && 'opacity-60')}>
            <ChartView
              type={panel.type}
              query={drawn.query}
              data={drawn.resp}
              resolution={drawn.resolution}
              onSelectRange={onSelectRange}
            />
          </div>
        ) : (
          <Skeleton className="h-full w-full" />
        )}
      </div>
      {drawn?.resp.truncated && <p className="text-xs text-muted-foreground">{t('truncated')}</p>}
    </Card>
  );
}

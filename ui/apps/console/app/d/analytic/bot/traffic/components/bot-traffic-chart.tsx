'use client';

import { useMemo } from 'react';
import { useTranslations } from 'next-intl';

import {
  ChartHeight,
  ChartPanel as Panel,
  ChartType,
} from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import type { Bot } from '@sentinez/proto/sentinez/types/observe/v1/bot';
import { Card } from '@sentinez/ui/components/card';
import { Skeleton } from '@sentinez/ui/components/skeleton';
import { ChartPanel } from '@/components/dashboard/chart-panel';
import type { ChartRange } from '@/components/dashboard/use-chart';
import { BotNotes, botsChartOf } from '../../components';
import { BotVolumeTable } from './bot-volume-table';

interface Props {
  /** At most MAX_BOTS */
  bots: readonly Bot[];
  resourceIds: readonly string[];
  range: ChartRange;
  onSelectRange: (from: number, to: number) => void;
}

/** The HTTP traffic of the bots over time, a line per bot, and their volume in a table */
export function BotTrafficChart({ bots, resourceIds, range, onSelectRange }: Props) {
  const t = useTranslations('BotTraffic');
  const chart = useMemo(() => botsChartOf(bots), [bots]);
  const { series, charted } = chart;
  const title = t('requests');
  const panel = useMemo(
    () =>
      Panel.fromPartial({
        id: 'bot-traffic',
        title,
        type: ChartType.CHART_TYPE_LINE,
        height: ChartHeight.CHART_HEIGHT_LARGE,
        query: series[0]?.queries[0],
      }),
    [title, series],
  );

  return (
    <div className="flex min-w-0 flex-col gap-2">
      {/* Without a filter the chart would be of the requests of everyone */}
      {series.length > 0 && (
        <ChartPanel
          panel={panel}
          series={series}
          resourceId={resourceIds}
          range={range}
          onSelectRange={onSelectRange}
          footer={(data) => <BotVolumeTable bots={charted} data={data} />}
        />
      )}
      <BotNotes chart={chart} />
    </div>
  );
}

/** Placeholder with the layout of a BotTrafficChart, shown while the bots load */
export function BotTrafficSkeleton() {
  return (
    <Card className="min-w-0 gap-2 p-4" aria-hidden>
      <div className="flex h-8 items-center">
        <Skeleton className="h-4 w-1/6" />
      </div>
      <Skeleton className="h-96 w-full" />
    </Card>
  );
}

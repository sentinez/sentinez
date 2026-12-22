'use client';

import { useId, useMemo, useState } from 'react';
import { useTranslations } from 'next-intl';
import { InfoIcon, PencilIcon } from 'lucide-react';

import {
  ChartHeight,
  ChartPanel as Panel,
  ChartType,
} from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import type { Bot } from '@sentinez/proto/sentinez/types/observe/v1/bot';
import { Button } from '@sentinez/ui/components/button';
import IsLoading from '@sentinez/ui/components/common/loading';
import { widthClassOf } from '@/components/dashboard/chart-model';
import { ChartPanel } from '@/components/dashboard/chart-panel';
import { byStatusClass } from '@/components/dashboard/chart-series';
import type { ChartRange } from '@/components/dashboard/use-chart';
import { useChartRange } from '@/components/dashboard/use-chart-range';
import { TimeRangePicker } from '@/components/event-explorer/time-range-picker';
import {
  PageLayout,
  PageLayoutContent,
  PageLayoutHeader,
  PageLayoutToolbar,
} from '@/components/page-layout';
import { RefreshButton } from '@/components/refresh-button';
import { useApi } from '@/hooks/use-api';
import { useSuperAdmin } from '@/hooks/use-super-admin';
import { getBot } from '@/lib/api/security';
import {
  BotNotes,
  DomainSelect,
  DomainsLimited,
  EmptyBox,
  botSplitOf,
  botsChartOf,
  useDomainPicker,
} from '../../components';
import { BotDialog } from '../components';

// The charts splitting the requests of the bot by a field of theirs
const SPLITS = [
  {
    title: 'responseStatus',
    type: ChartType.CHART_TYPE_AREA_PERCENT,
    width: 6,
    // every code, folded into its class
    query: { groupBy: 'status', limit: 10 },
    transform: byStatusClass,
  },
  {
    title: 'contentTypes',
    type: ChartType.CHART_TYPE_AREA_PERCENT,
    width: 6,
    query: { groupBy: 'response_content_type', limit: 5 },
  },
  {
    // a table: a fingerprint is too long for the axis of a bar
    title: 'topJa4',
    type: ChartType.CHART_TYPE_TABLE,
    width: 12,
    query: { groupBy: 'fingerprint', limit: 10 },
  },
] as const;

/** A known bot: the charts of its requests, its fields in a popup */
export default function View({ id }: { id: string }) {
  const t = useTranslations('BotDirectory');
  const tt = useTranslations('BotTraffic');
  const superAdmin = useSuperAdmin();
  const [open, setOpen] = useState(false);
  const { data, isLoading, refresh: reload } = useApi(getBot, { id });
  const domains = useDomainPicker();
  const { range, chartRange, pickRange, zoom, refresh } = useChartRange();
  const bot = data?.bot;

  // The page stays while a saved bot is loaded again
  if ((isLoading && !bot) || domains.loading) return <IsLoading />;
  return (
    <PageLayout>
      <PageLayoutHeader
        title={bot?.name || t('title')}
        subtitle={bot?.provider || t('detailSubtitle')}
      >
        {bot && (
          <Button size="sm" variant="outline" onClick={() => setOpen(true)}>
            {superAdmin ? <PencilIcon /> : <InfoIcon />}
            {superAdmin ? t('editTitle') : t('details')}
          </Button>
        )}
      </PageLayoutHeader>
      <PageLayoutContent size="full">
        <div className="w-full">
          <PageLayoutToolbar className="flex-wrap">
            <DomainSelect
              resources={domains.resources}
              domain={domains.domain}
              onChange={domains.setDomain}
            />
            <div className="ml-auto flex min-w-0 items-center gap-2">
              <TimeRangePicker value={range} onChange={pickRange} />
              <RefreshButton onRefresh={refresh} />
            </div>
          </PageLayoutToolbar>
          <DomainsLimited shown={domains.resources.length} total={domains.total} />
          {domains.resources.length === 0 ? (
            <EmptyBox>{tt('noDomains')}</EmptyBox>
          ) : (
            bot && (
              <BotCharts
                bot={bot}
                resourceIds={domains.resourceIds}
                range={chartRange}
                onSelectRange={zoom}
              />
            )
          )}
        </div>
      </PageLayoutContent>
      {bot && (
        <BotDialog
          bot={bot}
          open={open}
          onOpenChange={setOpen}
          readOnly={!superAdmin}
          onSaved={() => void reload()}
        />
      )}
    </PageLayout>
  );
}

interface ChartsProps {
  bot: Bot;
  resourceIds: readonly string[];
  range: ChartRange;
  onSelectRange: (from: number, to: number) => void;
}

function BotCharts({ bot, resourceIds, range, onSelectRange }: ChartsProps) {
  const t = useTranslations('BotDirectory');
  const tt = useTranslations('BotTraffic');
  // The tooltips of the charts show at the same time
  const syncId = useId();
  const requests = useMemo(() => botsChartOf([bot]), [bot]);
  const splits = useMemo(
    () => SPLITS.map((s) => ({ ...s, series: botSplitOf(bot, s.query) })),
    [bot],
  );
  const shared = { resourceId: resourceIds, range, onSelectRange, syncId };

  return (
    <div className="flex flex-col gap-4">
      <BotNotes chart={requests} />
      {/* Without a filter the charts would be of the requests of everyone */}
      {requests.series.length > 0 && (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-12">
          <ChartPanel
            {...shared}
            panel={Panel.fromPartial({
              id: 'requests',
              title: tt('requests'),
              type: ChartType.CHART_TYPE_LINE,
              height: ChartHeight.CHART_HEIGHT_MEDIUM,
              query: requests.series[0]?.queries[0],
            })}
            series={requests.series}
            className={widthClassOf(12)}
          />
          {splits.map((s) => (
            <ChartPanel
              key={s.title}
              {...shared}
              panel={Panel.fromPartial({
                id: s.title,
                title: t(s.title),
                type: s.type,
                height: ChartHeight.CHART_HEIGHT_MEDIUM,
                query: s.series[0]?.queries[0],
              })}
              series={s.series}
              transform={'transform' in s ? s.transform : undefined}
              className={widthClassOf(s.width)}
            />
          ))}
        </div>
      )}
    </div>
  );
}

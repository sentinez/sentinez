'use client';

import { useTranslations } from 'next-intl';

import { useChartRange } from '@/components/dashboard/use-chart-range';
import { EmptyBox } from '@/components/empty-box';
import { TimeRangePicker } from '@/components/event-explorer/time-range-picker';
import {
  PageLayout,
  PageLayoutContent,
  PageLayoutHeader,
  PageLayoutToolbar,
} from '@/components/page-layout';
import { Pager } from '@/components/pager';
import { RefreshButton } from '@/components/refresh-button';
import {
  BotSearchInput,
  DomainSelect,
  DomainsLimited,
  MAX_BOTS,
  useBotPages,
  useDomainPicker,
} from '../components';
import { BotTrafficChart, BotTrafficSkeleton } from './components';

/** The HTTP traffic of the known bots to the domains of the tenant, a page of them at a time */
export default function View() {
  const t = useTranslations('BotTraffic');
  const tb = useTranslations('BotDirectory');
  const tc = useTranslations('Common');
  const { resources, resourceIds, domain, setDomain, ...domains } = useDomainPicker();
  const { range, chartRange, pickRange, zoom, refresh } = useChartRange();

  const bots = useBotPages(MAX_BOTS);

  const loading = bots.loading || domains.loading;
  let empty = '';
  if (!loading && resources.length === 0) empty = t('noDomains');
  else if (!loading && bots.items.length === 0) empty = bots.query ? tc('noResults') : tb('empty');

  return (
    <PageLayout>
      <PageLayoutHeader title={t('title')} subtitle={t('subtitle')} />
      <PageLayoutContent size="full">
        <div className="w-full">
          <PageLayoutToolbar className="flex-wrap">
            <BotSearchInput value={bots.search} onChange={bots.onSearch} />
            <DomainSelect resources={resources} domain={domain} onChange={setDomain} />
            <div className="ml-auto flex min-w-0 items-center gap-2">
              <TimeRangePicker value={range} onChange={pickRange} />
              <RefreshButton onRefresh={refresh} />
            </div>
          </PageLayoutToolbar>
          <DomainsLimited shown={resources.length} total={domains.total} />
          {empty && <EmptyBox>{empty}</EmptyBox>}
          {loading && <BotTrafficSkeleton />}
          {!loading && !empty && (
            <BotTrafficChart
              bots={bots.items}
              resourceIds={resourceIds}
              range={chartRange}
              onSelectRange={zoom}
            />
          )}
          <Pager
            className="py-4"
            {...bots.pagination}
            total={bots.total}
            onPageChange={bots.onPageChange}
          />
        </div>
      </PageLayoutContent>
    </PageLayout>
  );
}

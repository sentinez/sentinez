'use client';

import { useCallback, useState } from 'react';
import { useTranslations } from 'next-intl';
import { PlusIcon } from 'lucide-react';

import { Button } from '@sentinez/ui/components/button';
import { Input } from '@sentinez/ui/components/input';
import { CardGrid } from '@/components/card-grid';
import { EmptyBox } from '@/components/empty-box';
import {
  PageLayout,
  PageLayoutContent,
  PageLayoutHeader,
  PageLayoutToolbar,
} from '@/components/page-layout';
import { Pager } from '@/components/pager';
import { RefreshButton } from '@/components/refresh-button';
import { usePagedList } from '@/hooks/use-paged-list';
import { useTenantId } from '@/hooks/use-tenant-id';
import type { Pages } from '@/lib/api/pages';
import { listResources } from '@/lib/api/platform';
import { resourceKey } from '@/lib/nav';
import { Link } from '@/lib/navigation';
import { DomainCard, DomainCardSkeleton, usePageVisitors } from './components';

// Fills the rows of the grid at one, two and three columns
const PAGE_SIZE = 24;
const SKELETONS = 6;

/** The domains of the tenant */
export default function View() {
  const t = useTranslations('Domain');
  const tc = useTranslations('Common');
  const [filter, setFilter] = useState('');
  const [tenantId] = useTenantId();

  const fetchPage = useCallback(
    async (page: Pages, signal: AbortSignal) => {
      const list = await listResources({ page, tenantIds: [tenantId] }, { signal });
      if (!list) throw new Error('list resources failed');
      return { items: list.resources, total: list.total };
    },
    [tenantId],
  );
  const { items, total, loading, refreshing, pagination, setPagination, refresh } = usePagedList(
    fetchPage,
    t('loadFailed'),
    PAGE_SIZE,
    // Wait for the selected tenant: it is unknown while rendering on the server
    tenantId !== '',
  );
  // The histogram needs the ids of the page, so it loads after the list: the
  // cards show first and their charts fill in when it comes.
  const visitors = usePageVisitors(items);

  // The API has no search: the filter is of the page shown
  const text = filter.trim().toLowerCase();
  const shown = items.filter((r) =>
    [resourceKey(r), r.name].some((name) => name.toLowerCase().includes(text)),
  );
  const pending = loading && !refreshing;

  return (
    <PageLayout>
      <PageLayoutHeader title={t('title')} subtitle={t('subtitle')}>
        <Button size="sm" asChild>
          <Link href="/d/console/domain/new">
            <PlusIcon className="size-4" />
            {tc('create')}
          </Link>
        </Button>
      </PageLayoutHeader>

      <PageLayoutContent size="full">
        <div className="w-full">
          <PageLayoutToolbar>
            <Input
              placeholder={tc('filterNames')}
              aria-label={tc('filterNames')}
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
              className="max-w-xs"
            />
            <RefreshButton loading={loading} onRefresh={refresh} />
          </PageLayoutToolbar>
          {!pending && shown.length === 0 ? (
            <EmptyBox>{text ? tc('noResults') : t('empty')}</EmptyBox>
          ) : (
            <CardGrid busy={loading}>
              {pending
                ? Array.from({ length: SKELETONS }, (_, i) => <DomainCardSkeleton key={i} />)
                : shown.map((r) => (
                    <DomainCard key={r.id} resource={r} visitors={visitors?.get(r.id)} />
                  ))}
            </CardGrid>
          )}
          <Pager
            className="py-4"
            {...pagination}
            total={total}
            onPageChange={(pageIndex) => setPagination((p) => ({ ...p, pageIndex }))}
          />
        </div>
      </PageLayoutContent>
    </PageLayout>
  );
}

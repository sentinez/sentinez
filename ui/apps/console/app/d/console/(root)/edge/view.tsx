'use client';

import Link from 'next/link';
import { useTranslations } from 'next-intl';
import { Info } from 'lucide-react';

import IsLoading from '@sentinez/ui/components/common/loading';
import { Button } from '@sentinez/ui/components/button';
import { PageLayout, PageLayoutContent, PageLayoutHeader } from '@/components/page-layout';
import { useApi } from '@/hooks/use-api';
import { useTenantId } from '@/hooks/use-tenant-id';
import type { ApiOptions } from '@/lib/api/options';
import { listResources } from '@/lib/api/tenant';
import { listDomainRoutes, listEdgeClusters } from '@/lib/api/edges';
import { EdgesCanvas, type EdgesTopology } from './components/edges-canvas';

/** The domains of the tenant and the edge clusters DNS steers them to */
export default function View() {
  const t = useTranslations('Edges');
  const [tenantId] = useTenantId();
  // nothing fetched (and the spinner shown) until a tenant is selected
  const { data: edges } = useApi(loadEdges, tenantId ? { tenantId } : null);

  return (
    <PageLayout>
      <PageLayoutHeader title={t('title')} subtitle={t('subtitle')} />
      <PageLayoutContent size="full">
        <p className="flex items-center gap-1.5 text-xs text-muted-foreground">
          <Info className="size-3.5 shrink-0" aria-hidden />
          {t('sampleNote')}
        </p>
        {!edges ? (
          <IsLoading />
        ) : edges.resources.length === 0 ? (
          <EmptyEdges />
        ) : (
          <div className="min-w-0 animate-in fade-in duration-500">
            <EdgesCanvas topology={edges} />
          </div>
        )}
      </PageLayoutContent>
    </PageLayout>
  );
}

function EmptyEdges() {
  const t = useTranslations('Edges');
  return (
    <div className="flex flex-col items-center gap-3 rounded-xl border border-dashed py-16 text-sm text-muted-foreground">
      {t('empty')}
      <Button size="sm" asChild>
        <Link href="/d/console/domain/new">{t('createDomain')}</Link>
      </Button>
    </div>
  );
}

// Every domain of the tenant, the clusters and the routes of the domains;
// throws when the domains fail to load (useApi toasts it)
async function loadEdges(
  { tenantId }: { tenantId: string },
  options?: ApiOptions,
): Promise<EdgesTopology> {
  const [list, clusters] = await Promise.all([
    listResources({ tenantIds: [tenantId] }, options),
    listEdgeClusters(),
  ]);
  if (!list) throw new Error('list resources failed');
  const routes = await listDomainRoutes({ resourceIds: list.resources.map((r) => r.id) });
  return {
    resources: list.resources,
    clusters: clusters?.clusters ?? [],
    routes: routes?.routes ?? [],
  };
}

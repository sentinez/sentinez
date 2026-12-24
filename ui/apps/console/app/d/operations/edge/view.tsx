'use client';

import { useCallback, useMemo } from 'react';
import { useTranslations } from 'next-intl';
import { Info } from 'lucide-react';

import IsLoading from '@sentinez/ui/components/common/loading';
import { Button } from '@sentinez/ui/components/button';
import { PageLayout, PageLayoutContent, PageLayoutHeader } from '@/components/page-layout';
import { useApi } from '@/hooks/use-api';
import { useSuperAdmin } from '@/hooks/use-super-admin';
import { useTenantId } from '@/hooks/use-tenant-id';
import { USE_SAMPLE } from '@/lib/api/fallback';
import type { ApiOptions } from '@/lib/api/options';
import { getTenant, listResources } from '@/lib/api/platform';
import { listDomainRoutes, listEdgeClusters } from '@/lib/api/edges';
import { Link } from '@/lib/navigation';
import { CreateClusterDialog } from './components/create-cluster-dialog';
import { EdgesCanvas, type EdgesTopology } from './components/edges-canvas';

/** The domains of the tenant and the edge clusters DNS steers them to */
export default function View() {
  const t = useTranslations('Edges');
  const [tenantId] = useTenantId();
  // nothing fetched (and the spinner shown) until a tenant is selected
  const { data: edges, refresh } = useApi(loadEdges, tenantId ? { tenantId } : null);
  // only a super admin adds clusters: the service refuses anyone else
  const superAdmin = useSuperAdmin();
  // stable: the canvas rebuilds its controls (every row) when they change
  const reload = useCallback(() => void refresh(), [refresh]);
  const addCluster = useMemo(
    () => superAdmin && <CreateClusterDialog onCreated={reload} />,
    [superAdmin, reload],
  );

  return (
    <PageLayout>
      <PageLayoutHeader title={t('title')} subtitle={t('subtitle')} />
      <PageLayoutContent size="full">
        {USE_SAMPLE && (
          <p className="flex items-center gap-1.5 text-xs text-muted-foreground">
            <Info className="size-3.5 shrink-0" aria-hidden />
            {t('sampleNote')}
          </p>
        )}
        {!edges ? (
          <IsLoading />
        ) : edges.resources.length === 0 ? (
          <EmptyEdges actions={addCluster} />
        ) : (
          <div className="min-w-0 animate-in fade-in duration-500">
            <EdgesCanvas
              topology={edges}
              actions={addCluster}
              onRouteSaved={superAdmin ? reload : undefined}
            />
          </div>
        )}
      </PageLayoutContent>
    </PageLayout>
  );
}

// No domain to draw: the link to create one, and the actions of the canvas
// (a super admin's button to add a cluster)
function EmptyEdges({ actions }: { actions?: React.ReactNode }) {
  const t = useTranslations('Edges');
  return (
    <div className="flex flex-col items-center gap-3 rounded-xl border border-dashed py-16 text-sm text-muted-foreground">
      {t('empty')}
      <div className="flex flex-wrap items-center justify-center gap-2">
        <Button size="sm" asChild>
          <Link href="/d/console/domain/new">{t('createDomain')}</Link>
        </Button>
        {actions}
      </div>
    </div>
  );
}

// The name of the tenant (its id when it has none or fails to load), every
// domain of it, the clusters and the routes of the domains; throws when the
// domains, the clusters or the routes fail to load (useApi toasts it)
async function loadEdges(
  { tenantId }: { tenantId: string },
  options?: ApiOptions,
): Promise<EdgesTopology> {
  const [tenant, list, clusters] = await Promise.all([
    getTenant({ id: tenantId }, options).catch(() => undefined),
    listResources({ tenantIds: [tenantId] }, options),
    listEdgeClusters({}, options),
  ]);
  if (!list) throw new Error('list resources failed');
  const resourceIds = list.resources.map((r) => r.id);
  // no domain, no route to ask for: an empty filter lists every route
  const routes = resourceIds.length > 0 ? await listDomainRoutes({ resourceIds }, options) : null;
  return {
    tenant: tenant?.tenant?.name || tenantId,
    resources: list.resources,
    clusters: clusters.clusters,
    routes: routes?.routes ?? [],
  };
}

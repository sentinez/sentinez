'use client';

import { useCallback, useMemo } from 'react';
import { useTranslations } from 'next-intl';

import IsLoading from '@sentinez/ui/components/common/loading';
import { Button } from '@sentinez/ui/components/button';
import { PageLayout, PageLayoutContent, PageLayoutHeader } from '@/components/page-layout';
import { SampleNote } from '@/components/sample-note';
import { useApi } from '@/hooks/use-api';
import { useSuperAdmin } from '@/hooks/use-super-admin';
import { useTenantId } from '@/hooks/use-tenant-id';
import type { ApiOptions } from '@/lib/api/options';
import { getTenant, listResources } from '@/lib/api/platform';
import { listDomainRoutes, listEdgeClusters } from '@/lib/api/edges';
import { SENTINEZ_TENANT_ID } from '@/lib/const';
import { Link } from '@/lib/navigation';
import { CreateClusterDialog } from './components/create-cluster-dialog';
import { EdgesCanvas, type EdgesTopology } from './components/edges-canvas';

/**
 * The domains of the tenant and the edge clusters DNS steers them to; the
 * domains of every tenant for the one that runs the platform
 */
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
        <SampleNote>{t('sampleNote')}</SampleNote>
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

// The name of the tenant (its id when it has none or fails to load), its
// domains, the clusters and the routes of the domains; throws when the
// domains, the clusters or the routes fail to load (useApi toasts it)
async function loadEdges(
  { tenantId }: { tenantId: string },
  options?: ApiOptions,
): Promise<EdgesTopology> {
  const everyTenant = tenantId === SENTINEZ_TENANT_ID;
  const [tenant, list, clusters] = await Promise.all([
    getTenant({ id: tenantId }, options).catch(() => undefined),
    listResources({ tenantIds: everyTenant ? [] : [tenantId] }, options),
    listEdgeClusters({}, options),
  ]);
  if (!list) throw new Error('list resources failed');
  // an empty filter lists every route: right for every tenant, whose domains
  // would make the URL too long, and never sent for a tenant without domains
  const resourceIds = everyTenant ? [] : list.resources.map((r) => r.id);
  const routes =
    list.resources.length > 0 ? await listDomainRoutes({ resourceIds }, options) : null;
  return {
    tenant: tenant?.tenant?.name || tenantId,
    resources: list.resources,
    clusters: clusters.clusters,
    routes: routes?.routes ?? [],
  };
}

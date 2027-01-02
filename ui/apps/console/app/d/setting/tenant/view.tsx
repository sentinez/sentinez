'use client';

import { Button } from '@sentinez/ui/components/button';
import IsLoading from '@sentinez/ui/components/common/loading';
import { ArrowLeftRight } from 'lucide-react';
import { useTranslations } from 'next-intl';

import { PageLayout, PageLayoutContent, PageLayoutHeader } from '@/components/page-layout';
import { useApi } from '@/hooks/use-api';
import { useTenantId } from '@/hooks/use-tenant-id';
import { useTenants } from '@/hooks/use-tenants';
import { getTenant } from '@/lib/api/platform';
import { SENTINEZ_TENANT_ID } from '@/lib/const';
import { Link } from '@/lib/navigation';

import { DangerCard, OverviewCard, ProfileCard } from './cards';

export default function View() {
  const t = useTranslations('Setting');
  const [tenantId] = useTenantId();
  // null skips the call when no tenant was picked
  const { data, isLoading, refresh } = useApi(getTenant, tenantId ? { id: tenantId } : null);

  const { refresh: refreshTenants } = useTenants();
  const onSaved = () => {
    void refresh();
    // the sidebar shows its name
    void refreshTenants();
  };

  // A tenant switched in the sidebar shows the spinner, not the previous one
  const tenant = data?.tenant?.id === tenantId ? data.tenant : undefined;

  if (isLoading && !tenant) return <IsLoading />;

  return (
    <PageLayout>
      <PageLayoutHeader title={t('tenantTitle')} subtitle={t('tenantSubtitle')}>
        <Button size="sm" variant="outline" asChild>
          <Link href="/tenant">
            <ArrowLeftRight />
            {t('switchTenant')}
          </Link>
        </Button>
      </PageLayoutHeader>
      <PageLayoutContent size="md">
        {tenant ? (
          <>
            {/* keyed: another tenant starts from its own name and description */}
            <ProfileCard key={tenant.id} tenant={tenant} onSaved={onSaved} />
            <OverviewCard tenant={tenant} />
            {/* the tenant that runs the platform is never deleted */}
            {tenant.id !== SENTINEZ_TENANT_ID && <DangerCard tenant={tenant} />}
          </>
        ) : (
          <div className="flex flex-col items-center gap-3 rounded-lg border border-dashed p-10 text-center">
            <p className="text-sm text-muted-foreground">
              {tenantId ? t('tenantNotFound') : t('noTenant')}
            </p>
            <Button size="sm" asChild>
              <Link href="/tenant">{t('pickTenant')}</Link>
            </Button>
          </div>
        )}
      </PageLayoutContent>
    </PageLayout>
  );
}

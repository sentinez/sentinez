import { getTranslations } from 'next-intl/server';

import { PageLayout, PageLayoutContent, PageLayoutHeader } from '@/components/page-layout';
import { OverviewView } from './view';

export default async function Page() {
  const t = await getTranslations('TenantOverview');

  return (
    <PageLayout>
      <PageLayoutHeader title={t('title')} subtitle={t('subtitle')} />
      <PageLayoutContent size="full">
        <OverviewView />
      </PageLayoutContent>
    </PageLayout>
  );
}

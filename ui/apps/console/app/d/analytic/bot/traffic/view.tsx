'use client';

import { ChartColumn } from 'lucide-react';
import { useTranslations } from 'next-intl';

import { PageLayout, PageLayoutContent, PageLayoutHeader } from '@/components/page-layout';
import { ComingSoon } from '../components/coming-soon';

/** The requests of the bots to the domains of the tenant */
export default function View() {
  const t = useTranslations('BotTraffic');

  return (
    <PageLayout>
      <PageLayoutHeader title={t('title')} subtitle={t('subtitle')} />
      <PageLayoutContent size="full">
        <ComingSoon icon={ChartColumn} text={t('comingSoon')} />
      </PageLayoutContent>
    </PageLayout>
  );
}

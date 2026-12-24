'use client';

import { memo } from 'react';
import { useTranslations } from 'next-intl';
import { SiteFooter } from '@sentinez/ui/core/site-footer';
import { ROOT_NAV } from '@/lib/nav';
import { Link } from '@/lib/navigation';

/**
 * The shared footer, with the console's tabs (those of the sidebar, without
 * each section's own page: the home) and texts. Memoized: it has no props,
 * the page around it re-renders on every navigation.
 */
function PreviewFooter() {
  const t = useTranslations('Footer');
  const nav = useTranslations('Nav');

  const columns = ROOT_NAV.map((section) => ({
    title: nav(section.titleKey),
    links: (section.items ?? [])
      .filter((item) => item.url !== section.url)
      .map((item) => ({ href: item.url, label: nav(item.titleKey) })),
  }));

  return (
    <SiteFooter
      columns={columns}
      tagline={[t('taglineTop'), t('taglineBottom')]}
      description={t('description')}
      sourceTitle={t('source')}
      rights={t('rights')}
      gophersCredit={t('gophers')}
      linkComponent={Link}
      // over the page above it, as the old footer
      className="z-1"
    />
  );
}

export default memo(PreviewFooter);

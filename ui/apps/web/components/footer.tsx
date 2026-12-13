'use client';

import Link from 'next/link';
import { FooterColumn, SiteFooter } from '@sentinez/ui/core/site-footer';

const COLUMNS: FooterColumn[] = [
  {
    title: 'Product',
    links: [
      { href: 'https://console.s6z.io.vn', label: 'Console' },
      { href: '/engineering', label: 'Engineering' },
    ],
  },
];

/**
 * The shared footer, with the site's links: a client component for next/link;
 * className overrides its own, e.g. its background.
 */
export function Footer({ className }: { className?: string }) {
  return <SiteFooter columns={COLUMNS} linkComponent={Link} className={className} />;
}

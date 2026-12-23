'use client';

import Link from 'next/link';
import { FooterColumn, SiteFooter } from '@sentinez/ui/core/site-footer';

import { CONSOLE_URL } from '@/lib/links';

const COLUMNS: FooterColumn[] = [
  {
    title: 'Product',
    links: [
      { href: CONSOLE_URL, label: 'Console' },
      { href: '/engineering', label: 'Engineering' },
    ],
  },
];

/**
 * The shared footer, with the site's links: a client component for next/link;
 * contentClassName overrides the classes of its content, e.g. its margins.
 */
export function Footer({ contentClassName }: { contentClassName?: string }) {
  return <SiteFooter columns={COLUMNS} linkComponent={Link} contentClassName={contentClassName} />;
}

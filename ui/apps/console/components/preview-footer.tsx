'use client';

import Link from 'next/link';
import { useRef } from 'react';
import { useTranslations } from 'next-intl';
import { ArrowUpRight } from 'lucide-react';
import { ROOT_NAV } from '@/lib/nav';
import { Wordmark } from './footer/wordmark';

type FooterLink = { href: string; label: string };

const GITHUB = 'https://github.com/sentinez/sentinez';
const GITLAB = 'https://gitlab.com/sentinez/sentinez';
const GOPHERS = 'https://github.com/egonelbre/gophers';

// The tabs of the sidebar, without each section's own page (the home)
const NAV_COLUMNS = ROOT_NAV.map((section) => ({
  titleKey: section.titleKey,
  items: (section.items ?? []).filter((item) => item.url !== section.url),
}));

const SOURCE_LINKS: FooterLink[] = [
  { href: GITHUB, label: 'GitHub' },
  { href: GITLAB, label: 'GitLab' },
];

function FooterLinkItem({ href, label }: FooterLink) {
  const className =
    'inline-flex items-center gap-1 text-sm text-foreground/90 transition-colors hover:text-primary';
  if (!href.startsWith('http')) {
    return (
      <Link href={href} className={className}>
        {label}
      </Link>
    );
  }
  return (
    <a href={href} target="_blank" rel="noopener noreferrer" className={className}>
      {label}
      <ArrowUpRight className="size-3.5 text-muted-foreground" aria-hidden />
    </a>
  );
}

export default function PreviewFooter() {
  const t = useTranslations('Footer');
  const nav = useTranslations('Nav');
  // The gopher of the wordmark follows the pointer over the whole footer
  const footerRef = useRef<HTMLElement>(null);

  const columns: { title: string; links: FooterLink[] }[] = [
    ...NAV_COLUMNS.map((col) => ({
      title: nav(col.titleKey),
      links: col.items.map((item) => ({ href: item.url, label: nav(item.titleKey) })),
    })),
    { title: t('source'), links: SOURCE_LINKS },
  ];

  return (
    <footer
      ref={footerRef}
      className="relative z-1 w-full shrink-0 border-t bg-background text-foreground"
    >
      <div className="w-full px-6 pt-12 pb-6 md:px-10">
        <div className="flex flex-col justify-between gap-10 md:flex-row">
          <div className="flex flex-col gap-4">
            <p className="text-xl leading-snug font-medium tracking-tight">
              {t('taglineTop')}
              <br />
              {t('taglineBottom')}
            </p>
            <p className="text-sm text-muted-foreground">{t('description')}</p>
          </div>
          <nav className="grid grid-cols-2 gap-x-12 gap-y-8 sm:grid-cols-4">
            {columns.map((col) => (
              <div key={col.title} className="flex flex-col gap-4">
                <span className="text-xs text-muted-foreground">{col.title}</span>
                {col.links.map((link) => (
                  <FooterLinkItem key={link.href} {...link} />
                ))}
              </div>
            ))}
          </nav>
        </div>

        <div className="mt-16">
          <Wordmark areaRef={footerRef} />
        </div>

        <div className="mt-12 flex flex-col gap-3 border-t pt-5 text-xs text-muted-foreground sm:flex-row sm:items-center sm:justify-between">
          <div className="flex flex-col gap-0.5">
            <span className="font-['Phudu',sans-serif] font-semibold text-foreground">
              SENTINÉZ LABS
            </span>
            <span>&#169; 2025–2026 {t('rights')}</span>
          </div>
          <a
            href={GOPHERS}
            target="_blank"
            rel="noopener noreferrer"
            className="transition-colors hover:text-foreground"
          >
            {t('gophers')}
          </a>
        </div>
      </div>
    </footer>
  );
}

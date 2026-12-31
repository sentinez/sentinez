'use client';

import { ComponentType, ReactNode, useRef } from 'react';
import { ArrowUpRight } from 'lucide-react';

import { BrandLabel } from '@sentinez/ui/core/brand-label';
import { GopherWordmark } from '@sentinez/ui/core/gopher-wordmark';
import { cn } from '@sentinez/ui/lib/utils';

type FooterLink = { href: string; label: string };
export type FooterColumn = { title: string; links: FooterLink[] };
type LinkProps = { href: string; className?: string; children: ReactNode };
/** A link of the app, e.g. next/link; a plain `a` by default. */
type FooterLinkComponent = ComponentType<LinkProps>;

const GOPHERS = 'https://github.com/egonelbre/gophers';

const SOURCE_LINKS: FooterLink[] = [
  { href: 'https://github.com/sentinez/sentinez', label: 'GitHub' },
  { href: 'https://gitlab.com/sentinez/sentinez', label: 'GitLab' },
];

const LINK_CLASS =
  'inline-flex items-center gap-1 text-sm text-foreground/80 transition-colors hover:text-foreground';

function PlainLink({ href, className, children }: LinkProps) {
  return (
    <a href={href} className={className}>
      {children}
    </a>
  );
}

type SiteFooterProps = {
  /** The columns of the app's links; a Source column follows them. */
  columns?: FooterColumn[];
  /** The two lines of the tagline. */
  tagline?: [string, string];
  description?: string;
  sourceTitle?: string;
  rights?: string;
  gophersCredit?: string;
  linkComponent?: FooterLinkComponent;
  /** Overrides of the footer's own classes, e.g. its background. */
  className?: string;
  /** The same for its content, e.g. its side margins. */
  contentClassName?: string;
};

/**
 * The footer of the Sentinéz apps: a tagline, link columns, the `SENTINÉZ`
 * wordmark whose gopher follows the pointer over the footer, the brand label
 * and the credits. The texts default to English.
 */
export function SiteFooter({
  columns = [],
  tagline = ['Stay vigilant.', 'See what reaches your origin.'],
  description = 'A small laboratory for a safer edge.',
  sourceTitle = 'Source',
  rights = 'All Rights Reserved',
  gophersCredit = 'Gophers by Egon Elbre · CC0',
  linkComponent: Link = PlainLink,
  className,
  contentClassName,
}: SiteFooterProps) {
  const footerRef = useRef<HTMLElement>(null);
  const all = [...columns, { title: sourceTitle, links: SOURCE_LINKS }];

  return (
    <footer
      ref={footerRef}
      className={cn(
        // apart from the page above it
        'relative mt-24 w-full shrink-0 border-t bg-background text-foreground',
        className,
      )}
    >
      <div className={cn('w-full px-6 pt-12 pb-6 md:px-10', contentClassName)}>
        <div className="flex flex-col justify-between gap-10 md:flex-row">
          <div className="flex flex-col gap-4">
            <p className="text-xl leading-snug font-medium tracking-tight">
              {tagline[0]}
              <br />
              {tagline[1]}
            </p>
            <p className="text-sm text-muted-foreground">{description}</p>
          </div>
          <nav className="grid grid-cols-2 gap-x-12 gap-y-8 sm:grid-cols-4">
            {all.map((col) => (
              <div key={col.title} className="flex flex-col gap-4">
                <span className="text-xs text-muted-foreground">{col.title}</span>
                {col.links.map(({ href, label }) =>
                  href.startsWith('http') ? (
                    <a
                      key={href}
                      href={href}
                      target="_blank"
                      rel="noopener noreferrer"
                      className={LINK_CLASS}
                    >
                      {label}
                      <ArrowUpRight className="size-3.5 text-muted-foreground" aria-hidden />
                    </a>
                  ) : (
                    <Link key={href} href={href} className={LINK_CLASS}>
                      {label}
                    </Link>
                  ),
                )}
              </div>
            ))}
          </nav>
        </div>

        <div className="mt-16">
          <GopherWordmark areaRef={footerRef} />
        </div>

        <div className="mt-12 flex flex-col gap-3 border-t pt-5 text-xs text-muted-foreground sm:flex-row sm:items-center sm:justify-between">
          <div className="flex flex-col gap-0.5">
            <span className="font-['Phudu',sans-serif] font-semibold text-foreground">
              SENTINÉZ LABS
            </span>
            <span>&#169; 2025–2026 {rights}</span>
            <a
              href={GOPHERS}
              target="_blank"
              rel="noopener noreferrer"
              className="transition-colors hover:text-foreground"
            >
              {gophersCredit}
            </a>
          </div>
          <BrandLabel />
        </div>
      </div>
    </footer>
  );
}

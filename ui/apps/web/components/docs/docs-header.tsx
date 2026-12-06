import Link from 'next/link';
import type { ReactNode } from 'react';

import { Button } from '@sentinez/ui/components/button';
import { SentinezLogo } from '@sentinez/ui/core/sentinez-logo';

import { ThemeToggle } from '@/components/docs/theme-toggle';

/**
 * The bar of the engineering pages: the mark, SENTINÉZ in Phudu and the
 * section, the other language, the theme; `nav` is the mobile page list
 */
export function DocsHeader({
  title,
  switchHref,
  switchLabel,
  nav,
}: {
  title: string;
  switchHref: string;
  switchLabel: string;
  nav: ReactNode;
}) {
  return (
    <header className="sticky top-0 z-40 border-b bg-background/90 backdrop-blur">
      <div className="mx-auto flex h-14 max-w-7xl items-center gap-2 px-4 md:px-8">
        {nav}
        <Link href="/" className="sz-logo-trigger flex items-center gap-1.5">
          <SentinezLogo full fill="currentColor" label="" className="size-5 text-(--brand)" />
          <span className="font-['Phudu',sans-serif] text-xl font-bold text-(--brand)">
            SENTINÉZ
          </span>
          <span className="ml-1 border-l pl-2.5 text-sm font-medium text-muted-foreground">
            {title}
          </span>
        </Link>
        <div className="ml-auto flex items-center gap-1">
          <Button variant="ghost" asChild>
            <Link href={switchHref} hrefLang={switchHref.split('/')[2]}>
              {switchLabel}
            </Link>
          </Button>
          <ThemeToggle />
        </div>
      </div>
    </header>
  );
}

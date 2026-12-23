import Link from 'next/link';
import type { ReactNode } from 'react';

import { Button } from '@sentinez/ui/components/button';

import { BrandLink } from '@/components/brand-link';
import { ThemeToggle } from '@/components/theme-toggle';
import type { Lang } from '@/lib/lang';

/**
 * The bar of the engineering pages: the mark, SENTINÉZ in Phudu and the
 * section, the other language, the theme; `nav` is the mobile page list
 */
export function DocsHeader({
  lang,
  title,
  switchHref,
  switchLabel,
  nav,
}: {
  lang: Lang;
  title: string;
  switchHref: string;
  switchLabel: string;
  nav: ReactNode;
}) {
  return (
    <header className="sticky top-0 z-40 border-b bg-background/90 backdrop-blur">
      <div className="mx-auto flex h-14 max-w-7xl items-center gap-2 px-4 md:px-8">
        {nav}
        <BrandLink lang={lang}>
          <span className="ml-1 border-l pl-2.5 text-sm font-medium text-muted-foreground">
            {title}
          </span>
        </BrandLink>
        <div className="ml-auto flex items-center gap-1">
          <Button variant="ghost" asChild>
            <Link href={switchHref} hrefLang={switchHref.split('/')[2]}>
              {switchLabel}
            </Link>
          </Button>
          <ThemeToggle lang={lang} />
        </div>
      </div>
    </header>
  );
}

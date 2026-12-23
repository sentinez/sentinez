import Link from 'next/link';

import { Button } from '@sentinez/ui/components/button';

import { BrandLink } from '@/components/brand-link';
import { docHref } from '@/lib/docs';
import { CONSOLE_URL, SOURCE_URL } from '@/lib/links';

const PILL = 'h-10 rounded-full px-4 md:h-9';

/** The bar of the home page: the links in pills on both sides of the name */
export function HomeHeader() {
  return (
    <header className="flex h-20 items-center justify-between gap-4 px-(--page-margin) md:grid md:grid-cols-[1fr_auto_1fr]">
      <nav aria-label="Documentation" className="hidden gap-2 md:flex">
        <Button variant="outline" className={PILL} asChild>
          <Link href="/engineering">Engineering</Link>
        </Button>
        <Button variant="outline" className={`${PILL} max-lg:hidden`} asChild>
          <Link href={docHref('en', '02-getting-started')}>Get started</Link>
        </Button>
      </nav>
      <BrandLink />
      <nav aria-label="Product" className="flex justify-end gap-2">
        <Button variant="outline" className={`${PILL} md:hidden`} asChild>
          <Link href="/engineering">Docs</Link>
        </Button>
        <Button variant="outline" className={`${PILL} max-md:hidden`} asChild>
          <a href={SOURCE_URL}>GitHub</a>
        </Button>
        <Button className={PILL} asChild>
          <a href={CONSOLE_URL}>Console</a>
        </Button>
      </nav>
    </header>
  );
}

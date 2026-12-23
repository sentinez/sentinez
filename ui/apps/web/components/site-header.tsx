import Link from 'next/link';
import type { ReactNode } from 'react';

import { Button } from '@sentinez/ui/components/button';

import { BrandLink } from '@/components/brand-link';
import { ThemeToggle } from '@/components/theme-toggle';
import { docHref, homeHref, otherLang, type Lang } from '@/lib/lang';
import { CONSOLE_URL, SOURCE_URL } from '@/lib/links';

const PILL = 'h-10 rounded-full px-4 md:h-9';
const ROUND = 'size-10 rounded-full p-0 md:size-9';
const ROUND_SMALL = 'size-8 rounded-full p-0';

const TEXT = {
  en: {
    docs: 'Documentation',
    engineering: 'Engineering',
    start: 'Get started',
    product: 'Product and settings',
    switch: 'Tiếng Việt',
  },
  vi: {
    docs: 'Tài liệu',
    engineering: 'Kỹ thuật',
    start: 'Bắt đầu',
    product: 'Sản phẩm và cài đặt',
    switch: 'English',
  },
} satisfies Record<Lang, object>;

/** The page in the other language, and the theme */
function Preferences({
  lang,
  switchHref,
  className,
}: {
  lang: Lang;
  switchHref: string;
  className: string;
}) {
  const t = TEXT[lang];
  const other = otherLang(lang);
  return (
    <>
      <Button variant="outline" className={className} asChild>
        <Link href={switchHref} hrefLang={other} title={t.switch}>
          <span className="uppercase">{other}</span>
          <span lang={other} className="sr-only">
            {t.switch}
          </span>
        </Link>
      </Button>
      <ThemeToggle lang={lang} variant="outline" className={className} />
    </>
  );
}

/**
 * The bar of every page, which stays at the top of the window: the links in
 * pills on both sides of the brand, with the other language and the theme. It
 * keeps to the margin of the page (`--page-margin`).
 *
 * A phone has room for a few of them only, on both sides to leave the middle
 * to the brand; the footer leads to the rest. A page with a `title`, shown
 * beside the brand, has its `menu` on the left and no link to the console.
 */
export function SiteHeader({
  lang,
  switchHref = homeHref(otherLang(lang)),
  title,
  menu,
}: {
  lang: Lang;
  /** The page in the other language, the home page by default */
  switchHref?: string;
  /** The section of the site */
  title?: string;
  /** Opens the pages of the section, on a phone */
  menu?: ReactNode;
}) {
  const t = TEXT[lang];
  const preferences = (className: string) => (
    <Preferences lang={lang} switchHref={switchHref} className={className} />
  );
  return (
    <header className="sticky top-0 z-40 grid h-20 grid-cols-[1fr_auto_1fr] items-center gap-2 bg-background/90 px-(--page-margin) backdrop-blur md:gap-4">
      <div className="flex gap-2 md:hidden">{menu ?? preferences(ROUND)}</div>
      <nav aria-label={t.docs} className="hidden gap-2 md:flex">
        {/* the title says it already */}
        {!title && (
          <Button variant="outline" className={PILL} asChild>
            <Link href={docHref(lang, '')}>{t.engineering}</Link>
          </Button>
        )}
        <Button variant="outline" className={title ? PILL : `${PILL} max-lg:hidden`} asChild>
          <Link href={docHref(lang, '02-getting-started')}>{t.start}</Link>
        </Button>
      </nav>
      <BrandLink lang={lang}>
        {title && (
          <span className="ml-1 border-l pl-2.5 text-sm font-medium whitespace-nowrap text-muted-foreground">
            {title}
          </span>
        )}
      </BrandLink>
      <nav aria-label={t.product} className="flex justify-end gap-2">
        <Button variant="outline" className={`${PILL} max-lg:hidden`} asChild>
          <a href={SOURCE_URL}>GitHub</a>
        </Button>
        <div className="flex gap-2 max-md:hidden">{preferences(ROUND)}</div>
        {menu && <div className="flex gap-1 md:hidden">{preferences(ROUND_SMALL)}</div>}
        <Button className={`${PILL} ${menu ? 'max-md:hidden' : 'max-[23.5rem]:hidden'}`} asChild>
          <a href={CONSOLE_URL}>Console</a>
        </Button>
      </nav>
    </header>
  );
}

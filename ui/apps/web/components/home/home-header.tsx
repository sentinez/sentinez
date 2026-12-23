import Link from 'next/link';

import { Button } from '@sentinez/ui/components/button';

import { BrandLink } from '@/components/brand-link';
import { ThemeToggle } from '@/components/theme-toggle';
import { docHref, homeHref, otherLang, type Lang } from '@/lib/lang';
import { CONSOLE_URL, SOURCE_URL } from '@/lib/links';

const PILL = 'h-10 rounded-full px-4 md:h-9';
const ROUND = 'size-10 rounded-full p-0 md:size-9';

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

/**
 * The bar of the home page: the links in pills on both sides of the name, with
 * the other language and the theme. A phone has room for the last ones only:
 * the cards and the footer lead to the rest.
 */
export function HomeHeader({ lang }: { lang: Lang }) {
  const t = TEXT[lang];
  const other = otherLang(lang);
  return (
    <header className="flex h-20 items-center justify-between gap-4 px-(--page-margin) md:grid md:grid-cols-[1fr_auto_1fr]">
      <nav aria-label={t.docs} className="hidden gap-2 md:flex">
        <Button variant="outline" className={PILL} asChild>
          <Link href={docHref(lang, '')}>{t.engineering}</Link>
        </Button>
        <Button variant="outline" className={`${PILL} max-lg:hidden`} asChild>
          <Link href={docHref(lang, '02-getting-started')}>{t.start}</Link>
        </Button>
      </nav>
      <BrandLink lang={lang} />
      <nav aria-label={t.product} className="flex justify-end gap-2">
        <Button variant="outline" className={`${PILL} max-lg:hidden`} asChild>
          <a href={SOURCE_URL}>GitHub</a>
        </Button>
        <Button variant="outline" className={ROUND} asChild>
          <Link href={homeHref(other)} hrefLang={other} title={t.switch}>
            <span className="uppercase">{other}</span>
            <span lang={other} className="sr-only">
              {t.switch}
            </span>
          </Link>
        </Button>
        <ThemeToggle lang={lang} variant="outline" className={ROUND} />
        <Button className={`${PILL} max-[23.5rem]:hidden`} asChild>
          <a href={CONSOLE_URL}>Console</a>
        </Button>
      </nav>
    </header>
  );
}

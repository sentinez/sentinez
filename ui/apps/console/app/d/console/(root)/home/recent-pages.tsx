'use client';

import { useTranslations } from 'next-intl';

import { useRecentPages } from '@/hooks/use-recent-pages';
import { useNavLabel } from '@/hooks/use-nav-label';
import { joinTrail, navPageOf } from '@/lib/nav';
import { Link } from '@/lib/navigation';

/**
 * The console pages the tenant opened last, as links: the title, and under
 * it the domain and the titles above it. Nothing until one was opened.
 */
export function RecentPages() {
  const t = useTranslations('Home');
  const label = useNavLabel();
  const urls = useRecentPages();

  // a page that left the navigation since it was recorded is skipped
  const pages = urls.flatMap((url) => {
    const page = navPageOf(url);
    return page ? [{ url, ...page }] : [];
  });
  if (!pages.length) return null;

  return (
    <section className="flex flex-col gap-2" aria-labelledby="recent-pages">
      <h2 id="recent-pages" className="px-1 text-xs font-medium text-muted-foreground">
        {t('recent')}
      </h2>
      <ul className="grid gap-2 sm:grid-cols-2">
        {pages.map(({ url, item, trail, domain }) => {
          const { title, trail: titles } = label({ item, trail });
          const above = domain ? [decodeURIComponent(domain), ...titles] : titles;
          return (
            <li key={url}>
              <Link
                href={url}
                className="flex items-center gap-3 rounded-lg border px-3 py-2 transition-colors hover:bg-muted"
              >
                {item.icon && <item.icon className="size-4 shrink-0 text-muted-foreground" />}
                <span className="flex min-w-0 flex-col">
                  <span className="truncate text-sm">{title}</span>
                  {above.length > 0 && (
                    <span className="truncate text-xs text-muted-foreground">
                      {joinTrail(above)}
                    </span>
                  )}
                </span>
              </Link>
            </li>
          );
        })}
      </ul>
    </section>
  );
}

import Link from 'next/link';

import { cn } from '@sentinez/ui/lib/utils';

import type { DocEntry } from '@/lib/docs';
import { type Lang, docHref } from '@/lib/lang';

/** The pages of a language, the current one marked */
export function DocsNav({
  docs,
  lang,
  page,
  label,
}: {
  docs: DocEntry[];
  lang: Lang;
  page: string;
  label: string;
}) {
  return (
    <nav aria-label={label}>
      <ul className="flex flex-col gap-0.5 text-sm">
        {docs.map((d) => {
          const current = d.slug === page;
          return (
            <li key={d.slug}>
              <Link
                href={docHref(lang, d.slug)}
                aria-current={current ? 'page' : undefined}
                className={cn(
                  'block rounded-lg px-2.5 py-1.5 transition-colors',
                  current
                    ? 'bg-muted font-medium text-foreground'
                    : 'text-muted-foreground hover:bg-muted/60 hover:text-foreground',
                )}
              >
                {d.title}
              </Link>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}

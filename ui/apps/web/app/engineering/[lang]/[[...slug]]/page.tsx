import { ArrowLeftIcon, ArrowRightIcon, SquarePenIcon } from 'lucide-react';
import type { Metadata } from 'next';
import Link from 'next/link';
import { notFound } from 'next/navigation';

import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from '@sentinez/ui/components/breadcrumb';
import { Button } from '@sentinez/ui/components/button';

import { Footer } from '@/components/footer';
import { DocsMobileNav } from '@/components/docs/docs-mobile-nav';
import { DocsNav } from '@/components/docs/docs-nav';
import { DocMarkdown } from '@/components/docs/markdown';
import { SiteHeader } from '@/components/site-header';
import { type DocEntry, docSourceUrl, listDocs, readDoc, titleOf } from '@/lib/docs';
import { LANGS, type Lang, docHref, isLang, otherLang } from '@/lib/lang';

interface Params {
  lang: string;
  slug?: string[];
}

export async function generateStaticParams() {
  const out: Params[] = [];
  for (const lang of LANGS) {
    for (const d of await listDocs(lang)) {
      out.push({ lang, slug: d.slug ? [d.slug] : [] });
    }
  }
  return out;
}

export const dynamicParams = false;

export async function generateMetadata({ params }: { params: Promise<Params> }): Promise<Metadata> {
  const { lang, slug } = await params;
  if (!isLang(lang)) return {};
  const src = await readDoc(lang, slug?.[0] ?? '');
  const title = src && titleOf(src, '');
  return { title: title ? `${title} — Sentinéz Engineering` : 'Sentinéz Engineering' };
}

const UI = {
  en: {
    title: 'Engineering',
    pages: 'Pages',
    previous: 'Previous',
    next: 'Next',
    edit: 'Edit on GitHub',
  },
  vi: {
    title: 'Kỹ thuật',
    pages: 'Các trang',
    previous: 'Trước',
    next: 'Tiếp',
    edit: 'Sửa trên GitHub',
  },
} satisfies Record<Lang, object>;

/** The page before and after `page` in the list */
function neighbours(docs: DocEntry[], page: string) {
  const i = docs.findIndex((d) => d.slug === page);
  return { prev: i > 0 ? docs[i - 1] : undefined, next: docs[i + 1] };
}

export default async function Page({ params }: { params: Promise<Params> }) {
  const { lang, slug } = await params;
  if (!isLang(lang) || (slug?.length ?? 0) > 1) notFound();
  const page = slug?.[0] ?? '';

  const [src, docs] = await Promise.all([readDoc(lang, page), listDocs(lang)]);
  if (src === null) notFound();

  const t = UI[lang];
  const current = docs.find((d) => d.slug === page);
  const { prev, next } = neighbours(docs, page);
  const nav = <DocsNav docs={docs} lang={lang} page={page} label={t.pages} />;

  return (
    <>
      {/* the margin of the bar: the sides of the centered page under it */}
      <div className="flex min-h-svh flex-col bg-background text-foreground [--page-margin:1rem] md:[--page-margin:max(2rem,calc((100%-80rem)/2+2rem))]">
        <SiteHeader
          lang={lang}
          title={t.title}
          switchHref={docHref(otherLang(lang), page)}
          menu={<DocsMobileNav title={t.pages}>{nav}</DocsMobileNav>}
        />
        <div className="mx-auto flex w-full max-w-7xl flex-1 gap-10 px-4 md:px-8">
          <aside className="hidden w-60 shrink-0 md:block">
            <div className="sticky top-20 max-h-[calc(100svh-5rem)] overflow-y-auto py-8">
              {nav}
            </div>
          </aside>
          <main className="flex min-w-0 flex-1 flex-col gap-8 py-8">
            <Breadcrumb>
              <BreadcrumbList>
                <BreadcrumbItem>
                  <BreadcrumbLink asChild>
                    <Link href={docHref(lang, '')}>{t.title}</Link>
                  </BreadcrumbLink>
                </BreadcrumbItem>
                {page && (
                  <>
                    <BreadcrumbSeparator />
                    <BreadcrumbItem>
                      <BreadcrumbPage>{current?.title}</BreadcrumbPage>
                    </BreadcrumbItem>
                  </>
                )}
              </BreadcrumbList>
            </Breadcrumb>
            <article className="max-w-3xl">
              <DocMarkdown src={src} lang={lang} />
            </article>
            <footer className="flex max-w-3xl flex-col gap-6 border-t pt-6">
              <Button variant="ghost" size="sm" className="self-start" asChild>
                <a href={docSourceUrl(lang, page)} target="_blank" rel="noreferrer">
                  <SquarePenIcon data-icon="inline-start" />
                  {t.edit}
                </a>
              </Button>
              <div className="grid gap-3 sm:grid-cols-2">
                {prev && <PageLink doc={prev} lang={lang} label={t.previous} dir="prev" />}
                {next && <PageLink doc={next} lang={lang} label={t.next} dir="next" />}
              </div>
            </footer>
          </main>
        </div>
      </div>
      {/* under the fold, after the page */}
      <Footer lang={lang} />
    </>
  );
}

/** The link to the previous or the next page */
function PageLink({
  doc,
  lang,
  label,
  dir,
}: {
  doc: DocEntry;
  lang: Lang;
  label: string;
  dir: 'prev' | 'next';
}) {
  const Icon = dir === 'prev' ? ArrowLeftIcon : ArrowRightIcon;
  return (
    <Button
      variant="outline"
      asChild
      className={
        dir === 'next'
          ? 'h-auto flex-col items-end py-3 sm:col-start-2'
          : 'h-auto flex-col items-start py-3'
      }
    >
      <Link href={docHref(lang, doc.slug)} rel={dir}>
        <span className="flex items-center gap-1 text-xs text-muted-foreground">
          {dir === 'prev' && <Icon />}
          {label}
          {dir === 'next' && <Icon />}
        </span>
        <span className="max-w-full truncate">{doc.title}</span>
      </Link>
    </Button>
  );
}

import { type ReactNode, isValidElement } from 'react';
import Link from 'next/link';
import Markdown, { type Components } from 'react-markdown';
import rehypeSlug from 'rehype-slug';
import remarkGfm from 'remark-gfm';

import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@sentinez/ui/components/table';

import { Mermaid } from '@/components/docs/mermaid';
import { resolveHref } from '@/lib/docs';
import type { Lang } from '@/lib/lang';

// below the sticky header (h-20) when a heading is the target of a link
const HEADING = 'scroll-mt-24 font-medium tracking-tight text-foreground';
// the brand blue: readable on both themes, unlike --primary on dark
const LINK = 'font-medium text-(--brand) underline-offset-4 hover:underline';
// a loose list (a paragraph per item): tighter than the paragraphs
const LIST = 'my-4 flex flex-col gap-1 pl-6 [&>li>p]:my-2';

/** The source of a ```mermaid block, undefined for any other */
function mermaidOf(block: ReactNode) {
  if (!isValidElement<{ className?: string; children?: ReactNode }>(block)) return;
  const { className, children } = block.props;
  if (className === 'language-mermaid') return String(children);
}

/** The elements of a doc page, on the theme tokens and the shared Table */
function components(lang: Lang): Components {
  return {
    h1: (p) => <h1 className={`${HEADING} mb-6 text-3xl sm:text-4xl`} {...p} />,
    h2: (p) => <h2 className={`${HEADING} mt-12 mb-4 border-b pb-2 text-2xl`} {...p} />,
    h3: (p) => <h3 className={`${HEADING} mt-8 mb-3 text-xl`} {...p} />,
    h4: (p) => <h4 className={`${HEADING} mt-6 mb-2 text-base`} {...p} />,
    p: (p) => <p className="my-4 leading-7" {...p} />,
    ul: (p) => <ul className={`${LIST} list-disc`} {...p} />,
    ol: (p) => <ol className={`${LIST} list-decimal`} {...p} />,
    blockquote: (p) => <blockquote className="my-4 border-l-2 pl-4 text-muted-foreground" {...p} />,
    hr: () => <hr className="my-10" />,
    pre: (p) => {
      const source = mermaidOf(p.children);
      if (source) return <Mermaid source={source} />;
      return (
        <pre
          className="my-4 overflow-x-auto rounded-xl bg-muted/50 p-4 font-mono text-[13px] leading-6 [&_code]:bg-transparent [&_code]:p-0 [&_code]:text-inherit"
          {...p}
        />
      );
    },
    code: (p) => <code className="rounded bg-muted px-1.5 py-0.5 font-mono text-[0.85em]" {...p} />,
    table: (p) => (
      <div className="my-6 overflow-hidden rounded-xl border">
        <Table {...p} />
      </div>
    ),
    thead: (p) => <TableHeader className="bg-muted/40" {...p} />,
    tbody: (p) => <TableBody {...p} />,
    tr: (p) => <TableRow className="hover:bg-transparent" {...p} />,
    th: (p) => <TableHead className="px-3 text-muted-foreground" {...p} />,
    td: (p) => <TableCell className="px-3 py-2.5 align-top whitespace-normal" {...p} />,
    a: ({ href = '', ...p }) => {
      const to = resolveHref(href, lang);
      if (to.startsWith('/')) return <Link href={to} className={LINK} {...p} />;
      const external = !to.startsWith('#');
      return (
        <a
          href={to}
          className={LINK}
          {...(external ? { target: '_blank', rel: 'noreferrer' } : {})}
          {...p}
        />
      );
    },
  };
}

/** A doc page: GitHub markdown, the headings with their ids */
export function DocMarkdown({ src, lang }: { src: string; lang: Lang }) {
  return (
    <div className="text-[15px] text-foreground/85">
      <Markdown
        remarkPlugins={[remarkGfm]}
        rehypePlugins={[rehypeSlug]}
        components={components(lang)}
      >
        {src}
      </Markdown>
    </div>
  );
}

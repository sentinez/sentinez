'use client';

import { Button } from '@sentinez/ui/components/button';
import { ChevronLeft } from 'lucide-react';
import { useTranslations } from 'next-intl';
import { ReactNode, useRef } from 'react';
import { cn } from '@sentinez/ui/lib/utils';
import { PAGE_LAYOUT_HEADER_HEIGHT } from '@/lib/layout-bars';
import { useRouter } from '@/lib/navigation';
import { useTurningHeader } from '@/hooks/use-turning-header';

/**
 * A page: its header, stuck to the top as the page scrolls up, over its
 * content. isolate: the header is over the content, not over TabLoading; flex-1:
 * it sticks down to the end of the screen on a short page.
 */
export function PageLayout({ children }: Readonly<{ children: ReactNode }>) {
  return <div className="page-layout isolate flex min-w-0 flex-1 flex-col">{children}</div>;
}

export interface PageLayoutHeaderProps {
  children?: ReactNode;
  title: string;
  subtitle: string;
}

export function PageLayoutHeader({ children, title, subtitle }: PageLayoutHeaderProps) {
  const router = useRouter();
  const t = useTranslations('Common');
  const head = useRef<HTMLDivElement>(null);
  useTurningHeader(head);

  return (
    // under the bars of ConsoleSidebarInset: hidden as the page scrolls down,
    // back as it scrolls up; z-11: over what sticks in the content (z-10)
    <div
      ref={head}
      className={cn(
        'page-header z-11 flex w-full items-center gap-1 border-b bg-background px-1 md:px-2',
        PAGE_LAYOUT_HEADER_HEIGHT,
      )}
    >
      <Button
        variant="ghost"
        size="icon"
        className="shrink-0"
        aria-label={t('back')}
        onClick={() => router.back()}
      >
        <ChevronLeft className="w-5 h-5" />
      </Button>
      {/* from sm, one row of its fixed height: the text truncates instead
            of wrapping, the actions stay beside it */}
      <div className="flex min-w-0 flex-1 flex-wrap items-center justify-between gap-x-4 gap-y-2 px-1 py-2 sm:flex-nowrap sm:p-2">
        <div className="flex min-w-0 flex-col gap-0.5">
          <h1 className="truncate text-base font-semibold tracking-tight">{title}</h1>
          <p className="line-clamp-2 text-sm text-muted-foreground sm:line-clamp-1">{subtitle}</p>
        </div>

        {children && (
          <div className="flex max-w-full shrink-0 flex-wrap items-center gap-2 sm:flex-nowrap">
            {children}
          </div>
        )}
      </div>
    </div>
  );
}

/** The widths of `PageLayoutContent`, from large to small. */
export type PageLayoutContentSize = 'full' | 'lg' | 'md' | 'sm';

const contentSizes: Record<PageLayoutContentSize, string> = {
  full: 'max-w-none',
  lg: 'max-w-5xl',
  md: 'max-w-3xl',
  sm: 'max-w-xl',
};

/**
 * The body of a page, under the header (the whole width), padded and spacing
 * its children, centred when narrower than the page. `size` sets its width,
 * from large to small: `full` the whole width (list pages, event logs,
 * dashboards), `lg` the default (details), `md`, and `sm` for the
 * create and update forms. Put the content in it directly: no wrapper with
 * its own `max-w-*`, `mx-auto` or vertical padding, they break the alignment.
 */
export function PageLayoutContent({
  children,
  size = 'lg',
}: Readonly<{ children: ReactNode; size?: PageLayoutContentSize }>) {
  return (
    <div className={cn('mx-auto flex w-full flex-col gap-6 p-4', contentSizes[size])}>
      {children}
    </div>
  );
}

/**
 * The row of controls (filter, refresh, columns) above a list table, spaced
 * from it; its top is the one of `PageLayoutContent`.
 */
export function PageLayoutToolbar({
  children,
  className,
}: Readonly<{ children: ReactNode; className?: string }>) {
  return <div className={cn('flex items-center gap-2 pb-4', className)}>{children}</div>;
}

'use client';

import { useTranslations } from 'next-intl';
import { ChevronLeft, ChevronRight } from 'lucide-react';

import { Button } from '@sentinez/ui/components/button';
import { cn } from '@sentinez/ui/lib/utils';

/**
 * The range and previous / next buttons of a list paged by hand (no
 * tanstack table: see TablePagination for those)
 */
export function Pager({
  pageIndex,
  pageSize,
  total,
  onPageChange,
  className,
}: {
  /** 0-based */
  pageIndex: number;
  pageSize: number;
  total: number;
  onPageChange: (pageIndex: number) => void;
  className?: string;
}) {
  const tp = useTranslations('Pagination');
  const from = total === 0 ? 0 : pageIndex * pageSize + 1;
  const to = Math.min(total, (pageIndex + 1) * pageSize);

  return (
    <div className={cn('flex items-center justify-between gap-4', className)}>
      <div className="text-sm text-muted-foreground tabular-nums">
        {tp('range', { from, to, total })}
      </div>
      <div className="flex items-center gap-1">
        <Button
          variant="outline"
          size="icon"
          className="h-8 w-8"
          aria-label={tp('previous')}
          disabled={pageIndex === 0}
          onClick={() => onPageChange(pageIndex - 1)}
        >
          <ChevronLeft />
        </Button>
        <Button
          variant="outline"
          size="icon"
          className="h-8 w-8"
          aria-label={tp('next')}
          disabled={to >= total}
          onClick={() => onPageChange(pageIndex + 1)}
        >
          <ChevronRight />
        </Button>
      </div>
    </div>
  );
}

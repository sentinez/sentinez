'use client';

import type { Table } from '@tanstack/react-table';
import { Skeleton } from '@sentinez/ui/components/skeleton';
import { TableCell, TableRow } from '@sentinez/ui/components/table';

const DEFAULT_ROWS = 5;

/** The height of a row of a list table: its menu button (h-8), padding and border */
export const LIST_ROW_CLASS = 'h-[49px]';

interface Props<T> {
  table: Table<T>;
  /** Holds the height of the rows it stands for, LIST_ROW_CLASS by default */
  rowClassName?: string;
  cellClassName?: string;
}

/**
 * Placeholder rows for a table body while its page is loading. Renders as
 * many rows as the table currently shows (capped by the page size), each as
 * tall, so the table keeps its height when the rows come back.
 */
export function TableSkeletonRows<T>({
  table,
  rowClassName = LIST_ROW_CLASS,
  cellClassName,
}: Props<T>) {
  const shown = table.getRowModel().rows.length || DEFAULT_ROWS;
  const rows = Math.min(shown, table.getState().pagination.pageSize);

  return Array.from({ length: rows }, (_, i) => (
    <TableRow key={i} className={rowClassName} aria-hidden>
      {table.getVisibleLeafColumns().map((column) => (
        <TableCell key={column.id} className={cellClassName}>
          <Skeleton className="h-5 w-full" />
        </TableCell>
      ))}
    </TableRow>
  ));
}

'use client';

import { flexRender, type Table } from '@tanstack/react-table';
import { useTranslations } from 'next-intl';

import {
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@sentinez/ui/components/table';
import { FixedTable } from '@/components/fixed-table';
import { RuleActivityContext } from '@/components/rule-activity';
import { LIST_ROW_CLASS, TableSkeletonRows } from '@/components/table-skeleton';
import type { RuleActivities } from '@/hooks/use-rule-activity';

// The description gives way to the other columns
const DESCRIPTION_MIN_WIDTH = 110;

interface Props<R> {
  table: Table<R>;
  loading: boolean;
  /** What activityColumn shows */
  activities: RuleActivities;
}

/** The table of a list page of rules */
export function RuleTable<R>({ table, loading, activities }: Props<R>) {
  const tc = useTranslations('Common');
  const { rows } = table.getRowModel();

  return (
    <div className="overflow-hidden rounded-md">
      <RuleActivityContext value={activities}>
        <FixedTable table={table} autoMinWidth={DESCRIPTION_MIN_WIDTH}>
          <TableHeader>
            {table.getHeaderGroups().map((group) => (
              <TableRow key={group.id}>
                {group.headers.map((header) => (
                  <TableHead
                    key={header.id}
                    style={
                      header.column.columnDef.size
                        ? { width: header.column.columnDef.size }
                        : undefined
                    }
                  >
                    {flexRender(header.column.columnDef.header, header.getContext())}
                  </TableHead>
                ))}
              </TableRow>
            ))}
          </TableHeader>
          <TableBody aria-busy={loading}>
            {loading ? (
              <TableSkeletonRows table={table} />
            ) : rows.length ? (
              rows.map((row) => (
                <TableRow key={row.id} className={LIST_ROW_CLASS}>
                  {row.getVisibleCells().map((cell) => (
                    <TableCell key={cell.id}>
                      {flexRender(cell.column.columnDef.cell, cell.getContext())}
                    </TableCell>
                  ))}
                </TableRow>
              ))
            ) : (
              <TableRow>
                <TableCell
                  colSpan={table.getVisibleLeafColumns().length}
                  className="h-24 text-center"
                >
                  {tc('noResults')}
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </FixedTable>
      </RuleActivityContext>
    </div>
  );
}

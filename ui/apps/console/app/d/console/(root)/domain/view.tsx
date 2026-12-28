'use client';

import { useCallback, useMemo, useState } from 'react';
import {
  flexRender,
  getCoreRowModel,
  getFilteredRowModel,
  useReactTable,
  type ColumnFiltersState,
  type VisibilityState,
} from '@tanstack/react-table';
import { useTranslations } from 'next-intl';
import { ChevronDown, PlusIcon } from 'lucide-react';

import type { Resource } from '@sentinez/proto/sentinez/apps/platform/v1/model';
import { Button } from '@sentinez/ui/components/button';
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from '@sentinez/ui/components/dropdown-menu';
import { Input } from '@sentinez/ui/components/input';
import {
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@sentinez/ui/components/table';
import { usePageVisitors } from '@/app/d/console/components/use-page-visitors';
import { FixedTable } from '@/components/fixed-table';
import {
  PageLayout,
  PageLayoutContent,
  PageLayoutHeader,
  PageLayoutToolbar,
} from '@/components/page-layout';
import { RefreshButton } from '@/components/refresh-button';
import { TablePagination } from '@/components/table-pagination';
import { LIST_ROW_CLASS, TableSkeletonRows } from '@/components/table-skeleton';
import { usePagedList } from '@/hooks/use-paged-list';
import { useTenantId } from '@/hooks/use-tenant-id';
import { useTlsModes } from '@/hooks/use-tls-modes';
import type { Pages } from '@/lib/api/pages';
import { listResources } from '@/lib/api/platform';
import { Link } from '@/lib/navigation';
import { VisitorsContext, getColumns } from './components';

/** The domains of the tenant */
export default function View() {
  const t = useTranslations('Domain');
  const tc = useTranslations('Common');
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([]);
  const [columnVisibility, setColumnVisibility] = useState<VisibilityState>({});
  const [tenantId] = useTenantId();

  const fetchPage = useCallback(
    async (page: Pages, signal: AbortSignal) => {
      const list = await listResources({ page, tenantIds: [tenantId] }, { signal });
      if (!list) throw new Error('list resources failed');
      return { items: list.resources, total: list.total };
    },
    [tenantId],
  );
  const { items, total, loading, refreshing, pagination, setPagination, pageCount, refresh } =
    usePagedList(
      fetchPage,
      t('loadFailed'),
      10,
      // Wait for the selected tenant: it is unknown while rendering on the server
      tenantId !== '',
    );
  // The histogram needs the ids of the page, so it loads after the list: the
  // rows show first and their charts fill in when it comes.
  const visitors = usePageVisitors(items);
  // The rows stay while their page is loaded again
  const pending = loading && !refreshing;

  const { labelOf } = useTlsModes();
  const columns = useMemo(() => getColumns(t, labelOf), [t, labelOf]);

  const table = useReactTable<Resource>({
    data: items,
    columns,
    getRowId: (r) => r.id,
    getCoreRowModel: getCoreRowModel(),
    getFilteredRowModel: getFilteredRowModel(),
    manualPagination: true,
    pageCount,
    onPaginationChange: setPagination,
    onColumnFiltersChange: setColumnFilters,
    onColumnVisibilityChange: setColumnVisibility,
    state: { columnFilters, columnVisibility, pagination },
  });
  // The API has no search: the filter is of the page shown
  const filter = (table.getColumn('domain')?.getFilterValue() as string) ?? '';
  const { rows } = table.getRowModel();

  return (
    <PageLayout>
      <PageLayoutHeader title={t('title')} subtitle={t('subtitle')}>
        <Button size="sm" asChild>
          <Link href="/d/console/domain/new">
            <PlusIcon className="size-4" />
            {tc('create')}
          </Link>
        </Button>
      </PageLayoutHeader>

      <PageLayoutContent size="full">
        <div className="w-full">
          <PageLayoutToolbar>
            <Input
              placeholder={tc('filterNames')}
              aria-label={tc('filterNames')}
              value={filter}
              onChange={(e) => table.getColumn('domain')?.setFilterValue(e.target.value)}
              className="max-w-xs"
            />
            <RefreshButton loading={loading} onRefresh={refresh} />
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="outline" className="ml-auto">
                  {tc('columns')} <ChevronDown />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                {table
                  .getAllColumns()
                  .filter((column) => column.getCanHide())
                  .map((column) => (
                    <DropdownMenuCheckboxItem
                      key={column.id}
                      checked={column.getIsVisible()}
                      onCheckedChange={(value) => column.toggleVisibility(!!value)}
                    >
                      {column.columnDef.meta?.label ?? column.id}
                    </DropdownMenuCheckboxItem>
                  ))}
              </DropdownMenuContent>
            </DropdownMenu>
          </PageLayoutToolbar>
          <div className="overflow-hidden rounded-md">
            <VisitorsContext value={visitors}>
              <FixedTable table={table}>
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
                  {pending ? (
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
                        {filter ? tc('noResults') : t('empty')}
                      </TableCell>
                    </TableRow>
                  )}
                </TableBody>
              </FixedTable>
            </VisitorsContext>
          </div>
          <TablePagination table={table} total={total} />
        </div>
      </PageLayoutContent>
    </PageLayout>
  );
}

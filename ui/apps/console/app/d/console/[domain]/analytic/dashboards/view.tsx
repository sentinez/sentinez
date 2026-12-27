'use client';

import { NameLink } from '@/components/hover-link';
import {
  flexRender,
  getCoreRowModel,
  getFilteredRowModel,
  getSortedRowModel,
  useReactTable,
  type ColumnDef,
  type ColumnFiltersState,
  type SortingState,
  type VisibilityState,
} from '@tanstack/react-table';
import {
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@sentinez/ui/components/table';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogFooter,
} from '@sentinez/ui/components/dialog';
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@sentinez/ui/components/dropdown-menu';
import { Button } from '@sentinez/ui/components/button';
import { Input } from '@sentinez/ui/components/input';
import { Link } from '@/lib/navigation';
import { toast } from '@/lib/toast';
import { ChevronDown, MoreHorizontal, PlusIcon } from 'lucide-react';
import { useTranslations } from 'next-intl';
import { listDashboards, type Pages, deleteDashboard } from '@/lib/api/analytic';
import { Dashboard } from '@sentinez/proto/sentinez/apps/analytic/v1/model';
import { ExportDialog } from '@/components/dashboard/export-dialog';
import { TablePagination } from '@/components/table-pagination';
import { LIST_ROW_CLASS, TableSkeletonRows } from '@/components/table-skeleton';
import { RefreshButton } from '@/components/refresh-button';
import { usePagedList } from '@/hooks/use-paged-list';
import { useResourceId } from '@/hooks/use-resource-id';
import {
  PageLayout,
  PageLayoutContent,
  PageLayoutHeader,
  PageLayoutToolbar,
} from '@/components/page-layout';
import { FixedTable } from '@/components/fixed-table';
import { useCallback, useMemo, useState } from 'react';

type DashboardTranslator = ReturnType<typeof useTranslations<'Dashboard'>>;
type CommonTranslator = ReturnType<typeof useTranslations<'Common'>>;

const getColumns = (
  t: DashboardTranslator,
  tc: CommonTranslator,
  onExport: (dashboard: Dashboard) => void,
  onDelete: (dashboard: Dashboard) => void,
): ColumnDef<Dashboard>[] => [
  {
    id: 'name',
    accessorFn: (r) => r.name,
    size: 220,
    meta: { label: t('name') },
    header: () => <div className="w-full">{t('name')}</div>,
    cell: ({ row }) => (
      <div className="w-full truncate">
        <NameLink href={`./dashboards/${row.original.id}`}>{row.original.name}</NameLink>
      </div>
    ),
  },
  {
    accessorKey: 'description',
    size: 0, // auto: takes the remaining width
    meta: { label: t('description') },
    header: () => <div>{t('description')}</div>,
    cell: ({ row }) => (
      <div className="truncate" title={row.original.description}>
        {row.original.description}
      </div>
    ),
  },
  {
    id: 'panels',
    size: 120,
    meta: { label: t('panels') },
    header: () => <div className="w-full text-right">{t('panels')}</div>,
    cell: ({ row }) => (
      <div className="w-full text-right tabular-nums">
        {row.original.layout?.panels.length ?? 0}
      </div>
    ),
  },
  {
    id: 'actions',
    size: 64,
    header: () => <div className="w-full" />,
    cell: ({ row }) => (
      <div className="w-full flex justify-center">
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="ghost" className="h-8 w-8 p-0">
              <MoreHorizontal />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onClick={() => onExport(row.original)}>
              {t('exportJson')}
            </DropdownMenuItem>
            <DropdownMenuItem variant="destructive" onClick={() => onDelete(row.original)}>
              {tc('delete')}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    ),
  },
];

export default function View() {
  const t = useTranslations('Dashboard');
  const tc = useTranslations('Common');
  const [deleting, setDeleting] = useState<Dashboard | null>(null);
  const [exporting, setExporting] = useState<Dashboard | null>(null);
  const [deletingBusy, setDeletingBusy] = useState(false);

  const [sorting, setSorting] = useState<SortingState>([]);
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([]);
  const [columnVisibility, setColumnVisibility] = useState<VisibilityState>({});

  // Only the rows of the resource of this domain
  const { resourceId, isLoading: resourceLoading } = useResourceId();
  const fetchPage = useCallback(
    async (page: Pages, signal: AbortSignal) => {
      if (!resourceId) return { items: [], total: 0 };
      const res = await listDashboards({ page, resourceIds: [resourceId] }, { signal });
      return { items: res.dashboards, total: res.total };
    },
    [resourceId],
  );
  const {
    items: dashboards,
    total,
    loading,
    pagination,
    setPagination,
    pageCount,
    refresh,
  } = usePagedList(fetchPage, t('loadFailed'), 10, !resourceLoading);

  const handleDelete = async () => {
    const id = deleting?.id;
    if (!id) return;
    setDeletingBusy(true);
    try {
      await deleteDashboard({ id });
      toast.success(t('deleted'));
      setDeleting(null);
      refresh();
    } catch {
      toast.error(t('deleteFailed'));
    } finally {
      setDeletingBusy(false);
    }
  };

  const columns = useMemo(() => getColumns(t, tc, setExporting, setDeleting), [t, tc]);

  const table = useReactTable<Dashboard>({
    data: dashboards,
    columns,
    onSortingChange: setSorting,
    onColumnFiltersChange: setColumnFilters,
    getCoreRowModel: getCoreRowModel(),
    manualPagination: true,
    pageCount,
    onPaginationChange: setPagination,
    getSortedRowModel: getSortedRowModel(),
    getFilteredRowModel: getFilteredRowModel(),
    onColumnVisibilityChange: setColumnVisibility,
    state: {
      sorting,
      columnFilters,
      columnVisibility,
      pagination,
    },
  });

  return (
    <PageLayout>
      <PageLayoutHeader title={t('title')} subtitle={t('subtitle')}>
        <Button size="sm" asChild>
          <Link href="./dashboards/new">
            <PlusIcon className="w-4 h-4" />
            {tc('create')}
          </Link>
        </Button>
      </PageLayoutHeader>

      <PageLayoutContent size="full">
        <div className="w-full">
          <PageLayoutToolbar>
            <Input
              placeholder={tc('filterNames')}
              value={(table.getColumn('name')?.getFilterValue() as string) ?? ''}
              onChange={(event) => table.getColumn('name')?.setFilterValue(event.target.value)}
              className="max-w-sm"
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
                  .map((column) => {
                    return (
                      <DropdownMenuCheckboxItem
                        key={column.id}
                        className="capitalize"
                        checked={column.getIsVisible()}
                        onCheckedChange={(value) => column.toggleVisibility(!!value)}
                      >
                        {column.columnDef.meta?.label ?? column.id}
                      </DropdownMenuCheckboxItem>
                    );
                  })}
              </DropdownMenuContent>
            </DropdownMenu>
          </PageLayoutToolbar>
          <div className="overflow-hidden rounded-md">
            <FixedTable table={table}>
              <TableHeader>
                {table.getHeaderGroups().map((headerGroup) => (
                  <TableRow key={headerGroup.id} className="max-h-fit">
                    {headerGroup.headers.map((header) => {
                      return (
                        <TableHead
                          key={header.id}
                          style={
                            header.column.columnDef.size
                              ? { width: header.column.columnDef.size }
                              : undefined
                          }
                        >
                          {header.isPlaceholder
                            ? null
                            : flexRender(header.column.columnDef.header, header.getContext())}
                        </TableHead>
                      );
                    })}
                  </TableRow>
                ))}
              </TableHeader>
              <TableBody aria-busy={loading}>
                {loading ? (
                  <TableSkeletonRows table={table} />
                ) : table.getRowModel().rows?.length ? (
                  table.getRowModel().rows.map((row) => (
                    <TableRow key={row.id} className={LIST_ROW_CLASS}>
                      {row.getVisibleCells().map((cell) => (
                        <TableCell key={cell.id}>
                          {flexRender(cell.column.columnDef.cell, cell.getContext())}
                        </TableCell>
                      ))}
                    </TableRow>
                  ))
                ) : (
                  <TableRow className="max-h-fit">
                    <TableCell colSpan={columns.length} className="h-24 text-center">
                      {tc('noResults')}
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </FixedTable>
          </div>
          <TablePagination table={table} total={total} />
        </div>
      </PageLayoutContent>

      {exporting && <ExportDialog dashboard={exporting} onClose={() => setExporting(null)} />}

      <Dialog open={!!deleting} onOpenChange={(o) => !o && setDeleting(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('deleteTitle')}</DialogTitle>
            <DialogDescription>
              {tc('deleteConfirm', { name: deleting?.name ?? '' })}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="secondary" onClick={() => setDeleting(null)}>
              {tc('cancel')}
            </Button>
            <Button variant="destructive" disabled={deletingBusy} onClick={handleDelete}>
              {deletingBusy ? tc('deleting') : tc('delete')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </PageLayout>
  );
}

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
import type { Pages } from '@/lib/api/security';
import BadgeStatus from '@/components/badge-status';
import { Badge } from '@sentinez/ui/components/badge';
import { Status } from '@sentinez/proto/sentinez/types/v1/known';
import { statusLabel } from '@/lib/type/security';
import { TablePagination } from '@/components/table-pagination';
import { TableSkeletonRows } from '@/components/table-skeleton';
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

/** What the list shows of a rule */
export interface ListedRule {
  id: string;
  name: string;
  description: string;
  status: Status;
  priority: number;
  actionParams?: { [key: string]: unknown } | undefined;
}

type RuleTranslator = ReturnType<
  typeof useTranslations<'SecRule' | 'TrafficRule' | 'CDNRule' | 'WaitingRoomRule'>
>;
type CommonTranslator = ReturnType<typeof useTranslations<'Common'>>;

/** The badge of the action of a rule */
export type ActionBadge = Pick<React.ComponentProps<typeof Badge>, 'variant'> & {
  label: string;
};

function getColumns<R extends ListedRule>(
  t: RuleTranslator,
  tc: CommonTranslator,
  path: string,
  actionOf: ((rule: R) => ActionBadge) | undefined,
  onDelete: (rule: R) => void,
): ColumnDef<R>[] {
  const columns: (ColumnDef<R> | false)[] = [
    {
      accessorKey: 'name',
      size: 220,
      meta: { label: t('name') },
      header: () => <div className="w-full">{t('name')}</div>,
      cell: ({ row }) => (
        <div className="w-full truncate">
          <NameLink href={`./${path}/${row.original.id}`}>{row.original.name}</NameLink>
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
    !!actionOf && {
      id: 'action',
      size: 140,
      meta: { label: t('action') },
      header: () => <div>{t('action')}</div>,
      cell: ({ row }) => {
        const { variant, label } = actionOf(row.original);
        const { actionParams } = row.original;
        const params = actionParams ? JSON.stringify(actionParams) : undefined;
        return (
          <div className="truncate" title={params}>
            <Badge variant={variant}>{label}</Badge>
          </div>
        );
      },
    },
    {
      accessorKey: 'status',
      size: 120,
      meta: { label: t('status') },
      header: () => <div>{t('status')}</div>,
      cell: ({ row }) => {
        const s = statusLabel(row.original.status);
        return (
          <div className="capitalize">
            <BadgeStatus status={s} value={s} />
          </div>
        );
      },
    },
    {
      accessorKey: 'priority',
      size: 100,
      meta: { label: t('priority') },
      header: () => <div className="w-full text-right">{t('priority')}</div>,
      cell: ({ row }) => {
        return <div className="w-full text-right">{row.original.priority}</div>;
      },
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
              <DropdownMenuItem
                onClick={() => navigator.clipboard.writeText(row.original.id || '')}
              >
                {t('copyRuleId')}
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
  return columns.filter((c) => c !== false);
}

interface Props<R extends ListedRule> {
  /** The messages of the rules */
  namespace: 'SecRule' | 'TrafficRule' | 'CDNRule' | 'WaitingRoomRule';
  /** The route of their pages, under the current one */
  path: string;
  /** The rules of the resource, a page at a time */
  list: (
    page: Pages,
    resourceId: string,
    signal: AbortSignal,
  ) => Promise<{ items: R[]; total: number }>;
  remove: (id: string) => Promise<unknown>;
  /**
   * The badge of the action of a rule, none for the rules without one;
   * stable (useCallback), as the columns are built from it
   */
  actionOf?: (rule: R) => ActionBadge;
}

/** The list page of the rules of a kind: filter, columns, paging, delete */
export function RuleListView<R extends ListedRule>({
  namespace,
  path,
  list,
  remove,
  actionOf,
}: Props<R>) {
  const t = useTranslations(namespace);
  const tc = useTranslations('Common');
  const [deleting, setDeleting] = useState<R | null>(null);
  const [deletingBusy, setDeletingBusy] = useState(false);

  const [sorting, setSorting] = useState<SortingState>([]);
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([]);
  const [columnVisibility, setColumnVisibility] = useState<VisibilityState>({});
  const [rowSelection, setRowSelection] = useState({});

  // Only the rows of the resource of this domain
  const { resourceId, isLoading: resourceLoading } = useResourceId();
  const fetchPage = useCallback(
    async (page: Pages, signal: AbortSignal) => {
      if (!resourceId) return { items: [], total: 0 };
      return list(page, resourceId, signal);
    },
    [list, resourceId],
  );
  const {
    items: rules,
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
      await remove(id);
      toast.success(t('deleted'));
      setDeleting(null);
      refresh();
    } catch {
      toast.error(t('deleteFailed'));
    } finally {
      setDeletingBusy(false);
    }
  };

  const columns = useMemo(
    () => getColumns<R>(t, tc, path, actionOf, setDeleting),
    [t, tc, path, actionOf],
  );

  const table = useReactTable<R>({
    data: rules,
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
    onRowSelectionChange: setRowSelection,
    state: {
      sorting,
      columnFilters,
      columnVisibility,
      rowSelection,
      pagination,
    },
  });

  return (
    <PageLayout>
      <PageLayoutHeader title={t('title')} subtitle={t('subtitle')}>
        <Button size="sm" asChild>
          <Link href={`./${path}/new`}>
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
                    <TableRow key={row.id} className="max-h-fit">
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

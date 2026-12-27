'use client';

import { NameLink } from '@/components/hover-link';
import {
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
import { listSecRateLimits, type Pages, deleteSecRateLimit } from '@/lib/api/security';
import BadgeStatus from '@/components/badge-status';
import { RULE_EVENTS } from '@/components/event-explorer/rule-events';
import { SecRateLimit } from '@sentinez/proto/sentinez/apps/security/v1/model';
import { statusLabel } from '@/lib/type/security';
import { TablePagination } from '@/components/table-pagination';
import { activityColumn } from '@/components/rule-activity';
import { RefreshButton } from '@/components/refresh-button';
import { usePagedList } from '@/hooks/use-paged-list';
import { useRuleActivity } from '@/hooks/use-rule-activity';
import { useResourceId } from '@/hooks/use-resource-id';
import {
  PageLayout,
  PageLayoutContent,
  PageLayoutHeader,
  PageLayoutToolbar,
} from '@/components/page-layout';
import { RuleTable } from '@/components/rule-table';
import { useCallback, useMemo, useState } from 'react';

type RateLimiterTranslator = ReturnType<typeof useTranslations<'RateLimiter'>>;
type CommonTranslator = ReturnType<typeof useTranslations<'Common'>>;

export const getColumns = (
  t: RateLimiterTranslator,
  tc: CommonTranslator,
  onDelete: (rule: SecRateLimit) => void,
): ColumnDef<SecRateLimit>[] => [
  {
    id: 'name',
    accessorFn: (r) => r.name,
    size: 200,
    meta: { label: t('name') },
    header: () => <div className="w-full">{t('name')}</div>,
    cell: ({ row }) => (
      <div className="w-full truncate">
        <NameLink href={`./sec-rate-limit/${row.original.id}`}>{row.original.name}</NameLink>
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
  activityColumn(tc, RULE_EVENTS.rateLimit),
  {
    id: 'limit',
    size: 130,
    meta: { label: t('limit') },
    header: () => <div>{t('limit')}</div>,
    cell: ({ row }) => (
      <div className="truncate tabular-nums">
        {t('limitValue', {
          max: row.original.maxRequests,
          window: row.original.timeWindow || '?',
        })}
      </div>
    ),
  },
  {
    id: 'timeout',
    size: 110,
    meta: { label: t('blockTimeout') },
    header: () => <div>{t('blockTimeout')}</div>,
    cell: ({ row }) => <div className="truncate tabular-nums">{row.original.timeout || '—'}</div>,
  },
  {
    accessorKey: 'status',
    size: 110,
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
    size: 80,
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
            <DropdownMenuItem onClick={() => navigator.clipboard.writeText(row.original.id || '')}>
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

export default function View() {
  const t = useTranslations('RateLimiter');
  const tc = useTranslations('Common');
  const [deleting, setDeleting] = useState<SecRateLimit | null>(null);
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
      const res = await listSecRateLimits({ page, resourceIds: [resourceId] }, { signal });
      return { items: res.secratelimits, total: res.total };
    },
    [resourceId],
  );
  const {
    items: rules,
    total,
    loading,
    pagination,
    setPagination,
    pageCount,
    refresh,
    reloadKey,
  } = usePagedList(fetchPage, t('loadFailed'), 10, !resourceLoading);

  const activities = useRuleActivity(rules, RULE_EVENTS.rateLimit, resourceId, reloadKey);

  const handleDelete = async () => {
    const id = deleting?.id;
    if (!id) return;
    setDeletingBusy(true);
    try {
      await deleteSecRateLimit({ id });
      toast.success(t('deleted'));
      setDeleting(null);
      refresh();
    } catch {
      toast.error(t('deleteFailed'));
    } finally {
      setDeletingBusy(false);
    }
  };

  const columns = useMemo(() => getColumns(t, tc, setDeleting), [t, tc]);

  const table = useReactTable<SecRateLimit>({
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
          <Link href="./sec-rate-limit/new">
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
          <RuleTable table={table} loading={loading} activities={activities} />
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

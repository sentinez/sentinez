'use client';

import { useCallback, useMemo, useState } from 'react';
import Link from 'next/link';
import { useTranslations } from 'next-intl';
import {
  flexRender,
  getCoreRowModel,
  useReactTable,
  type ColumnDef,
  type VisibilityState,
} from '@tanstack/react-table';
import { ChevronDown, MoreHorizontal, PlusIcon } from 'lucide-react';

import type { Bot } from '@sentinez/proto/sentinez/types/observe/v1/bot';
import { Badge } from '@sentinez/ui/components/badge';
import { Button } from '@sentinez/ui/components/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@sentinez/ui/components/dialog';
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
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
import { FixedTable } from '@/components/fixed-table';
import { NameLink } from '@/components/hover-link';
import {
  PageLayout,
  PageLayoutContent,
  PageLayoutHeader,
  PageLayoutToolbar,
} from '@/components/page-layout';
import { RefreshButton } from '@/components/refresh-button';
import { TablePagination } from '@/components/table-pagination';
import { TableSkeletonRows } from '@/components/table-skeleton';
import { useDebounced } from '@/hooks/use-debounced';
import { usePagedList } from '@/hooks/use-paged-list';
import { useSuperAdmin } from '@/hooks/use-super-admin';
import { deleteBot, listBots, type Pages } from '@/lib/api/security';
import { toast } from '@/lib/toast';

type BotTranslator = ReturnType<typeof useTranslations<'BotDirectory'>>;
type CommonTranslator = ReturnType<typeof useTranslations<'Common'>>;

// The limit of ListBotsRequest.query
const QUERY_MAX_LEN = 128;

// The first of values and how many follow, on one line; all in its tooltip
function ListCell({ values }: { values: string[] }) {
  if (values.length === 0) return <span className="text-muted-foreground">-</span>;
  return (
    <div className="flex min-w-0 items-center gap-1.5" title={values.slice(0, 20).join('\n')}>
      <span className="truncate font-mono text-xs">{values[0]}</span>
      {values.length > 1 && (
        <span className="shrink-0 text-xs text-muted-foreground">+{values.length - 1}</span>
      )}
    </div>
  );
}

function getColumns(
  t: BotTranslator,
  tc: CommonTranslator,
  // undefined for who may not delete a bot
  onDelete: ((bot: Bot) => void) | undefined,
): ColumnDef<Bot>[] {
  return [
    {
      accessorKey: 'name',
      size: 200,
      meta: { label: t('name') },
      header: () => t('name'),
      cell: ({ row }) => (
        <div className="truncate">
          <NameLink href={`./directory/${row.original.id}`}>{row.original.name}</NameLink>
        </div>
      ),
    },
    {
      accessorKey: 'provider',
      size: 160,
      meta: { label: t('provider') },
      header: () => t('provider'),
      cell: ({ row }) => <div className="truncate">{row.original.provider || '-'}</div>,
    },
    {
      accessorKey: 'description',
      size: 0, // auto: takes the remaining width
      meta: { label: t('description') },
      header: () => t('description'),
      cell: ({ row }) => (
        <div className="truncate" title={row.original.description}>
          {row.original.description}
        </div>
      ),
    },
    {
      accessorKey: 'tags',
      size: 200,
      meta: { label: t('tags') },
      header: () => t('tags'),
      cell: ({ row }) => (
        <div className="flex gap-1 overflow-hidden" title={row.original.tags.join(', ')}>
          {row.original.tags.map((tag) => (
            <Badge key={tag} variant="secondary">
              {tag}
            </Badge>
          ))}
        </div>
      ),
    },
    {
      accessorKey: 'userAgents',
      size: 180,
      meta: { label: t('userAgents') },
      header: () => t('userAgents'),
      cell: ({ row }) => <ListCell values={row.original.userAgents} />,
    },
    {
      accessorKey: 'ips',
      size: 180,
      meta: { label: t('ips') },
      header: () => t('ips'),
      cell: ({ row }) => <ListCell values={row.original.ips} />,
    },
    {
      id: 'actions',
      size: 64,
      enableHiding: false,
      header: () => null,
      cell: ({ row }) => (
        <div className="flex justify-center">
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="ghost" size="icon" className="size-8" aria-label={t('actions')}>
                <MoreHorizontal />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem onClick={() => navigator.clipboard.writeText(row.original.id)}>
                {t('copyId')}
              </DropdownMenuItem>
              {onDelete && (
                <DropdownMenuItem variant="destructive" onClick={() => onDelete(row.original)}>
                  {tc('delete')}
                </DropdownMenuItem>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      ),
    },
  ];
}

/** The known bots, shared by every tenant; only a super admin writes them */
export default function View() {
  const t = useTranslations('BotDirectory');
  const tc = useTranslations('Common');
  const superAdmin = useSuperAdmin();
  const [search, setSearch] = useState('');
  const query = useDebounced(search.trim());
  const [columnVisibility, setColumnVisibility] = useState<VisibilityState>({});
  const [deleting, setDeleting] = useState<Bot | null>(null);

  const fetchPage = useCallback(
    async (page: Pages, signal: AbortSignal) => {
      const res = await listBots({ page, query }, { signal });
      return { items: res.bots, total: res.total };
    },
    [query],
  );
  const { items, total, loading, pagination, setPagination, pageCount, refresh } = usePagedList(
    fetchPage,
    t('loadFailed'),
  );

  const columns = useMemo(
    () => getColumns(t, tc, superAdmin ? setDeleting : undefined),
    [t, tc, superAdmin],
  );
  const table = useReactTable<Bot>({
    data: items,
    columns,
    getCoreRowModel: getCoreRowModel(),
    manualPagination: true,
    pageCount,
    onPaginationChange: setPagination,
    onColumnVisibilityChange: setColumnVisibility,
    state: { columnVisibility, pagination },
  });

  return (
    <PageLayout>
      <PageLayoutHeader title={t('title')} subtitle={t('subtitle')}>
        {superAdmin && (
          <Button size="sm" asChild>
            <Link href="./directory/new">
              <PlusIcon className="size-4" />
              {tc('create')}
            </Link>
          </Button>
        )}
      </PageLayoutHeader>

      <PageLayoutContent size="full">
        <div className="w-full">
          <PageLayoutToolbar>
            <Input
              placeholder={t('search')}
              aria-label={t('search')}
              maxLength={QUERY_MAX_LEN}
              value={search}
              onChange={(e) => {
                setSearch(e.target.value);
                setPagination((p) => (p.pageIndex ? { ...p, pageIndex: 0 } : p));
              }}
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
                {loading ? (
                  <TableSkeletonRows table={table} />
                ) : table.getRowModel().rows.length ? (
                  table.getRowModel().rows.map((row) => (
                    <TableRow key={row.id}>
                      {row.getVisibleCells().map((cell) => (
                        <TableCell key={cell.id}>
                          {flexRender(cell.column.columnDef.cell, cell.getContext())}
                        </TableCell>
                      ))}
                    </TableRow>
                  ))
                ) : (
                  <TableRow>
                    <TableCell colSpan={columns.length} className="h-24 text-center">
                      {query ? tc('noResults') : t('empty')}
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </FixedTable>
          </div>
          <TablePagination table={table} total={total} />
        </div>
      </PageLayoutContent>

      <DeleteDialog bot={deleting} onClose={() => setDeleting(null)} onDeleted={refresh} />
    </PageLayout>
  );
}

// Confirms the deletion of bot; closed without one
function DeleteDialog({
  bot,
  onClose,
  onDeleted,
}: {
  bot: Bot | null;
  onClose: () => void;
  onDeleted: () => void;
}) {
  const t = useTranslations('BotDirectory');
  const tc = useTranslations('Common');
  const [busy, setBusy] = useState(false);

  const handleDelete = async () => {
    if (!bot) return;
    setBusy(true);
    try {
      await deleteBot({ id: bot.id });
      toast.success(t('deleted'));
      onClose();
      onDeleted();
    } catch {
      toast.error(t('deleteFailed'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={!!bot} onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('deleteTitle')}</DialogTitle>
          <DialogDescription>{tc('deleteConfirm', { name: bot?.name ?? '' })}</DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="secondary" onClick={onClose}>
            {tc('cancel')}
          </Button>
          <Button variant="destructive" disabled={busy} onClick={handleDelete}>
            {busy ? tc('deleting') : tc('delete')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

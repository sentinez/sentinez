'use client';

import { createContext, useContext } from 'react';
import type { ColumnDef } from '@tanstack/react-table';
import { MoreHorizontal } from 'lucide-react';
import type { useTranslations } from 'next-intl';

import type { Resource } from '@sentinez/proto/sentinez/apps/platform/v1/model';
import type { TlsMode } from '@sentinez/proto/sentinez/dmz/edge/v1/types';
import { Button } from '@sentinez/ui/components/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@sentinez/ui/components/dropdown-menu';
import { UniqueVisitorChart, type VisitorBucket } from '@/app/d/console/components/chart';
import BadgeStatus from '@/components/badge-status';
import { NameLink } from '@/components/hover-link';
import { domainHref, resourceKey } from '@/lib/nav';
import { resourceStatus } from '@/lib/resource';

/**
 * The visitors of the domains, by resource id; undefined while they load. A
 * context, not an argument of the columns: other columns would draw every
 * cell, and chart, from scratch
 */
export const VisitorsContext = createContext<Map<string, VisitorBucket[]> | undefined>(undefined);

function VisitorsCell({ id }: { id: string }) {
  return <UniqueVisitorChart data={useContext(VisitorsContext)?.get(id)} />;
}

/** The columns of the domains; the visitors come from a VisitorsContext */
export const getColumns = (
  t: ReturnType<typeof useTranslations<'Domain'>>,
  tlsLabelOf: (mode: TlsMode) => string,
): ColumnDef<Resource>[] => [
  {
    // The domain and the resource name both match the name filter
    id: 'domain',
    accessorFn: (r) => `${resourceKey(r)} ${r.name}`,
    size: 0, // auto: takes the remaining width
    meta: { label: t('domain') },
    header: () => <div>{t('domain')}</div>,
    cell: ({ row }) => {
      const domain = resourceKey(row.original);
      return (
        <div className="truncate lowercase" title={domain}>
          <NameLink href={domainHref(domain, 'tenant/resource')}>{domain}</NameLink>
        </div>
      );
    },
  },
  {
    id: 'name',
    size: 180,
    meta: { label: t('name') },
    header: () => <div>{t('name')}</div>,
    cell: ({ row }) => (
      <div className="truncate font-mono text-xs" title={row.original.name}>
        {row.original.name || '—'}
      </div>
    ),
  },
  {
    id: 'tlsMode',
    size: 180,
    meta: { label: t('tlsMode') },
    header: () => <div>{t('tlsMode')}</div>,
    cell: ({ row }) => {
      const label = tlsLabelOf(row.original.tlsMode);
      return (
        <div className="truncate" title={label}>
          {label}
        </div>
      );
    },
  },
  {
    id: 'visitors',
    size: 200,
    meta: { label: t('uniqueVisitor') },
    header: () => <div className="truncate">{t('uniqueVisitor')}</div>,
    cell: ({ row }) => <VisitorsCell id={row.original.id} />,
  },
  {
    id: 'status',
    size: 110,
    meta: { label: t('status') },
    header: () => <div>{t('status')}</div>,
    cell: ({ row }) => {
      const status = resourceStatus(row.original);
      return (
        <div className="capitalize">
          <BadgeStatus status={status} value={status} />
        </div>
      );
    },
  },
  {
    id: 'actions',
    size: 64,
    enableHiding: false,
    header: () => <div className="w-full" />,
    cell: ({ row }) => (
      <div className="flex w-full justify-center">
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="ghost" className="h-8 w-8 p-0" aria-label={t('actions')}>
              <MoreHorizontal />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onClick={() => navigator.clipboard.writeText(row.original.id)}>
              {t('copyResourceId')}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    ),
  },
];

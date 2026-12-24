'use client';

import { memo } from 'react';
import { MoreHorizontal } from 'lucide-react';
import { useTranslations } from 'next-intl';

import type { Resource } from '@sentinez/proto/sentinez/apps/platform/v1/model';
import { statusToJSON } from '@sentinez/proto/sentinez/types/v1/known';
import { Button } from '@sentinez/ui/components/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@sentinez/ui/components/dropdown-menu';
import { Skeleton } from '@sentinez/ui/components/skeleton';
import { UniqueVisitorChart, type VisitorBucket } from '@/app/d/console/components/chart';
import BadgeStatus from '@/components/badge-status';
import { CARD_ACTION_CLASS, CARD_LINK_CLASS, CardCell } from '@/components/card-grid';
import { ChartFrame } from '@/components/chart-frame';
import { HoverLink } from '@/components/hover-link';
import { useTlsModes } from '@/hooks/use-tls-modes';
import { SPARKLINE } from '@/lib/chart';
import { domainHref, resourceKey } from '@/lib/nav';

// STATUS_ACTIVE -> "active"
const statusOf = (r: Resource) => statusToJSON(r.status).replace('STATUS_', '').toLowerCase();

interface Props {
  resource: Resource;
  /** undefined while the histogram loads */
  visitors?: VisitorBucket[];
}

/** A domain of the tenant; the whole card links to its page, but its chart */
export const DomainCard = memo(function DomainCard({ resource, visitors }: Props) {
  const t = useTranslations('Domain');
  const { labelOf } = useTlsModes();
  const name = resourceKey(resource);
  const status = statusOf(resource);
  const tlsMode = labelOf(resource.tlsMode);

  return (
    <CardCell interactive>
      <div className="flex items-start gap-2">
        <div className="min-w-0 flex-1">
          <h2 className="truncate text-lg leading-snug font-medium lowercase" title={name}>
            <HoverLink href={domainHref(name, 'tenant/resource')} className={CARD_LINK_CLASS}>
              {name}
            </HoverLink>
          </h2>
          <p className="truncate font-mono text-xs text-muted-foreground" title={resource.name}>
            {resource.name || '-'}
          </p>
        </div>
        <BadgeStatus status={status} value={status} />
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              variant="ghost"
              size="icon"
              className={CARD_ACTION_CLASS}
              aria-label={t('actions')}
            >
              <MoreHorizontal />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onClick={() => navigator.clipboard.writeText(resource.id)}>
              {t('copyResourceId')}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
      <dl className="flex items-center justify-between gap-3">
        <dt className="shrink-0 text-xs text-muted-foreground">{t('tlsMode')}</dt>
        <dd className="truncate text-sm" title={tlsMode}>
          {tlsMode}
        </dd>
      </dl>
      <div className="mt-auto flex flex-col gap-1 pt-3">
        <p className="text-xs text-muted-foreground">{t('uniqueVisitor')}</p>
        <ChartFrame className={SPARKLINE.frameClassName}>
          {visitors && <UniqueVisitorChart data={visitors} />}
        </ChartFrame>
      </div>
    </CardCell>
  );
});

/** Placeholder with the layout of a DomainCard, shown while the domains load */
export function DomainCardSkeleton() {
  return (
    <CardCell aria-hidden>
      <div className="flex items-start justify-between gap-2">
        <Skeleton className="h-5 w-3/5" />
        <Skeleton className="h-5 w-16 rounded-full" />
      </div>
      <Skeleton className="h-3 w-1/4" />
      <Skeleton className="h-4 w-full" />
      <Skeleton className="mt-auto h-10 w-full" />
    </CardCell>
  );
}

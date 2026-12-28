'use client';

import { memo } from 'react';
import { Globe } from 'lucide-react';
import { useTranslations } from 'next-intl';

import type { Resource } from '@sentinez/proto/sentinez/apps/platform/v1/model';
import { Skeleton } from '@sentinez/ui/components/skeleton';
import { cn } from '@sentinez/ui/lib/utils';
import { UniqueVisitorChart, type VisitorBucket } from '@/app/d/console/components/chart';
import BadgeStatus from '@/components/badge-status';
import { CARD_LINK_CLASS } from '@/components/card-grid';
import { HoverLink } from '@/components/hover-link';
import { domainHref, resourceKey } from '@/lib/nav';
import { resourceStatus } from '@/lib/resource';
import { HOME_ROW_CLASS, HOME_ROW_HEIGHT } from './row-class';
import { useHomeDomains } from './use-home-domains';

interface CardProps {
  resource: Resource;
  /** undefined while the histogram loads */
  visitors?: VisitorBucket[];
}

/** A domain: the whole card links to its page, but its chart */
const DomainCard = memo(function DomainCard({ resource, visitors }: CardProps) {
  const t = useTranslations('Domain');
  const name = resourceKey(resource);
  const status = resourceStatus(resource);

  return (
    <li className={cn(HOME_ROW_CLASS, 'relative has-[a:focus-visible]:bg-muted')}>
      <Globe className="size-4 shrink-0 text-muted-foreground" aria-hidden />
      <div className="flex min-w-0 flex-1 flex-col">
        <HoverLink
          href={domainHref(name, 'tenant/resource')}
          title={name}
          className={cn('truncate text-sm lowercase', CARD_LINK_CLASS)}
        >
          {name}
        </HoverLink>
        {resource.name && (
          <span className="truncate text-xs text-muted-foreground">{resource.name}</span>
        )}
      </div>
      <div className="w-24 shrink-0 max-md:hidden" title={t('uniqueVisitor')}>
        <UniqueVisitorChart data={visitors} />
      </div>
      <BadgeStatus status={status} value={status} />
    </li>
  );
});

/**
 * The domains the tenant opened last, or the first ones of the domain page when
 * it opened none, as cards. Nothing when it has no domain.
 */
export function HomeDomains({ className }: { className?: string }) {
  const t = useTranslations('Home');
  const { resources, visitors, expected, recent } = useHomeDomains();
  if (resources?.length === 0) return null;

  return (
    <section className={className} aria-labelledby="home-domains" aria-busy={!resources}>
      <h2 id="home-domains" className="px-1 text-xs font-medium text-muted-foreground">
        {t(recent ? 'recentDomains' : 'domains')}
      </h2>
      <ul className="grid gap-2">
        {resources
          ? resources.map((r) => (
              <DomainCard key={r.id} resource={r} visitors={visitors?.get(r.id)} />
            ))
          : Array.from({ length: expected }, (_, i) => (
              <li key={i} aria-hidden>
                <Skeleton className={cn('w-full rounded-lg', HOME_ROW_HEIGHT)} />
              </li>
            ))}
      </ul>
    </section>
  );
}

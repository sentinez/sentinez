'use client';

import type { ReactNode } from 'react';
import { CalendarClock, CalendarX2, Hourglass, type LucideIcon } from 'lucide-react';
import { useTranslations } from 'next-intl';

import { Skeleton } from '@sentinez/ui/components/skeleton';
import { cn } from '@sentinez/ui/lib/utils';
import { CARD_LINK_CLASS, CardCell } from '@/components/card-grid';
import { CompactNumber } from '@/components/compact-number';
import { HoverLink } from '@/components/hover-link';
import { SPARKLINE } from '@/lib/chart';
import { missingReason } from '@/lib/recap';
import { type RecapPoint, RecapSparkline } from './recap-chart';
import { usePeriodLabel } from './use-period-label';

/** The card of a year fills the last row of the grid */
export const YEAR_CARD_CLASS = 'col-span-full';

interface Figure {
  label: string;
  value: number;
}

interface Props {
  title: string;
  href: string;
  figures: Figure[];
  points: RecapPoint[];
  /** A button beside the title, over the link */
  action?: ReactNode;
  className?: string;
}

/** A recap that can be opened; the whole card links to it */
export function RecapCard({ title, href, figures, points, action, className }: Props) {
  return (
    <CardCell interactive className={className}>
      <div className="flex items-start gap-2">
        <h2 className="min-w-0 flex-1 truncate text-lg leading-snug font-medium first-letter:uppercase">
          <HoverLink href={href} className={CARD_LINK_CLASS}>
            {title}
          </HoverLink>
        </h2>
        {action}
      </div>
      <dl className="grid grid-cols-3 gap-3">
        {figures.map((f) => (
          <div key={f.label} className="min-w-0">
            <dt className="truncate text-xs text-muted-foreground" title={f.label}>
              {f.label}
            </dt>
            <dd>
              <CompactNumber value={f.value} className="text-xl font-semibold tabular-nums" />
            </dd>
          </div>
        ))}
      </dl>
      <div className={cn('mt-auto', SPARKLINE.frameClassName)}>
        <RecapSparkline points={points} />
      </div>
    </CardCell>
  );
}

const REASON_ICONS: Record<ReturnType<typeof missingReason>, LucideIcon> = {
  upcoming: CalendarClock,
  preparing: Hourglass,
  noData: CalendarX2,
};

/** A period ending at end without a recap to open, and why */
export function LockedRecapCard({
  title,
  end,
  now,
  className,
}: {
  title: string;
  end: Date;
  now: Date;
  className?: string;
}) {
  const t = useTranslations('Recap');
  const label = usePeriodLabel();
  const reason = missingReason(end, now);
  const Icon = REASON_ICONS[reason];

  return (
    <CardCell className={cn('bg-muted/30 text-muted-foreground', className)}>
      <h2 className="truncate text-lg leading-snug font-medium first-letter:uppercase">{title}</h2>
      <p className="flex items-center gap-2 text-sm">
        <Icon className="size-4 shrink-0" aria-hidden />
        {t(reason, { date: label.date(end) })}
      </p>
    </CardCell>
  );
}

/** Placeholder with the layout of a RecapCard */
export function RecapCardSkeleton({ className }: { className?: string }) {
  return (
    <CardCell aria-hidden className={className}>
      <Skeleton className="h-5 w-2/5" />
      <Skeleton className="h-10 w-full" />
      <Skeleton className="mt-auto h-10 w-full" />
    </CardCell>
  );
}

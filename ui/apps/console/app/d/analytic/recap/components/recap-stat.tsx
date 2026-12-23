'use client';

import type { ReactNode } from 'react';
import { ArrowDown, ArrowUp, Minus } from 'lucide-react';
import { useFormatter, useTranslations } from 'next-intl';

import { cn } from '@sentinez/ui/lib/utils';
import { SHARE_FORMAT } from '@/lib/number';

/** The numbers of a recap side by side, as many as fit */
export function StatGrid({ children }: { children: ReactNode }) {
  return (
    <dl className="grid grid-cols-2 gap-x-6 gap-y-5 sm:grid-cols-[repeat(auto-fit,minmax(9rem,1fr))]">
      {children}
    </dl>
  );
}

interface Props {
  label: string;
  /** As shown; a dash when there is nothing to measure */
  value: string;
  /** The whole value, on hover */
  title?: string;
  note?: string;
  /** The number, and that of the month before; no comparison without the latter */
  current?: number | null;
  previous?: number | null;
  /** Errors, attacks and latency: it is their rise that is bad */
  lowerIsBetter?: boolean;
}

/** A number of a recap, and how it changed since the month before */
export function RecapStat({ label, value, title, note, current, previous, lowerIsBetter }: Props) {
  return (
    <div className="min-w-0">
      <dt className="text-sm text-muted-foreground">{label}</dt>
      <dd className="flex flex-col gap-0.5">
        <span className="text-2xl font-bold tabular-nums" title={title}>
          {value}
        </span>
        {note && <span className="text-xs text-muted-foreground">{note}</span>}
        {previous !== undefined && (
          <Change current={current ?? null} previous={previous} lowerIsBetter={lowerIsBetter} />
        )}
      </dd>
    </div>
  );
}

// Green for the better, red for the worse; the arrow tells the direction
function Change({
  current,
  previous,
  lowerIsBetter = false,
}: {
  current: number | null;
  previous: number | null;
  lowerIsBetter?: boolean;
}) {
  const t = useTranslations('Recap');
  const format = useFormatter();
  // Nothing to divide by, or to compare
  const change = current === null || !previous ? null : (current - previous) / previous;
  // What shows as 0% has no direction
  const flat = change === null || Math.abs(change) < 0.0005;
  const Icon = flat ? Minus : change > 0 ? ArrowUp : ArrowDown;
  const better = !flat && change > 0 !== lowerIsBetter;
  const color = flat
    ? 'text-muted-foreground'
    : better
      ? 'text-emerald-600 dark:text-emerald-400'
      : 'text-red-600 dark:text-red-400';

  return (
    <span
      className={cn('flex items-center gap-1 text-xs tabular-nums', color)}
      title={t('sincePrevious')}
    >
      {change === null ? (
        '—'
      ) : (
        <>
          <Icon className="size-3" aria-hidden />
          {format.number(change, { ...SHARE_FORMAT, signDisplay: 'exceptZero' })}
        </>
      )}
      <span className="sr-only">{t('sincePrevious')}</span>
    </span>
  );
}

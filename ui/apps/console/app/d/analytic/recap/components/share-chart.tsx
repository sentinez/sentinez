'use client';

import { useFormatter, useTranslations } from 'next-intl';

import { CompactNumber } from '@/components/compact-number';
import { type PiePart, PieParts } from '@/components/pie-parts';
import { compactNumber, SHARE_FORMAT } from '@/lib/number';
import { shareOf } from './figures';
import { RecapFigure } from './recap-figure';

/** What a total is made of: a donut, and the value and the share of each part */
export function ShareChart({ title, parts }: { title: string; parts: PiePart[] }) {
  const t = useTranslations('Recap');
  const format = useFormatter();
  const total = parts.reduce((sum, p) => sum + p.value, 0);

  return (
    <RecapFigure title={title}>
      {total === 0 ? (
        <p className="text-sm text-muted-foreground">{t('noData')}</p>
      ) : (
        <div className="flex items-center gap-6">
          <div className="size-36 shrink-0" aria-hidden>
            <PieParts parts={parts} valueOf={compactNumber} />
          </div>
          <dl className="flex min-w-0 flex-1 flex-col gap-2 text-sm">
            {parts.map((p) => (
              <div key={p.id} className="flex items-center gap-2">
                <span
                  aria-hidden
                  className="size-2.5 shrink-0 rounded-[2px]"
                  style={{ backgroundColor: p.color }}
                />
                <dt className="min-w-0 flex-1 truncate text-muted-foreground" title={p.label}>
                  {p.label}
                </dt>
                <dd className="flex shrink-0 gap-2 tabular-nums">
                  <CompactNumber value={p.value} className="font-medium" />
                  <span className="w-12 text-right text-muted-foreground">
                    {format.number(shareOf(p.value, total) ?? 0, SHARE_FORMAT)}
                  </span>
                </dd>
              </div>
            ))}
          </dl>
        </div>
      )}
    </RecapFigure>
  );
}

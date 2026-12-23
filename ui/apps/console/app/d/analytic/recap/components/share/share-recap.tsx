'use client';

import { useMemo } from 'react';
import { useTranslations } from 'next-intl';

import type { Recap, YearRecap } from '@sentinez/proto/sentinez/apps/analytic/v1/recap';
import { useApi } from '@/hooks/use-api';
import { getYearRecap } from '@/lib/api/analytic';
import { dayPointsOf, monthPointsOf } from '../figures';
import { usePeriodLabel } from '../use-period-label';
import { ShareDialog, SharePanel, SharePanelLoading } from './share-dialog';

/** Shares the recap of a month; nothing to share without a request */
export function ShareMonth({ recap, compact }: { recap: Recap; compact?: boolean }) {
  if (!recap.summary?.traffic?.requests) return null;
  return (
    <ShareDialog compact={compact}>
      <MonthPanel recap={recap} />
    </ShareDialog>
  );
}

function MonthPanel({ recap }: { recap: Recap }) {
  const label = usePeriodLabel();
  const points = useMemo(() => dayPointsOf(recap.summary), [recap]);
  return (
    <SharePanel
      summary={recap.summary}
      period={label.monthYear(recap.periodStart)}
      points={points}
      labelOf={label.day}
    />
  );
}

/** Shares the recap of a year; nothing to share without a request */
export function ShareYear({ recap }: { recap: YearRecap }) {
  if (!recap.summary?.traffic?.requests) return null;
  return (
    <ShareDialog>
      <YearPanel recap={recap} />
    </ShareDialog>
  );
}

/** Shares the recap of a year from its card: it is only fetched once asked */
export function ShareYearCard({ tenantId, year }: { tenantId: string; year: number }) {
  return (
    <ShareDialog compact>
      <FetchedYearPanel tenantId={tenantId} year={year} />
    </ShareDialog>
  );
}

function FetchedYearPanel({ tenantId, year }: { tenantId: string; year: number }) {
  const t = useTranslations('Recap');
  const { data, isLoading } = useApi(getYearRecap, { tenantId, year });

  if (isLoading) return <SharePanelLoading />;
  if (!data?.recap) return <p className="text-muted-foreground">{t('loadFailed')}</p>;
  return <YearPanel recap={data.recap} />;
}

function YearPanel({ recap }: { recap: YearRecap }) {
  const label = usePeriodLabel();
  const points = useMemo(() => monthPointsOf(recap.months, (m) => m.requests), [recap]);
  return (
    <SharePanel
      summary={recap.summary}
      period={String(recap.year)}
      points={points}
      labelOf={label.month}
      avgUniqueVisitors={recap.avgUniqueVisitors}
    />
  );
}

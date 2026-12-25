'use client';

import { useNow, useTranslations } from 'next-intl';

import type { Recap } from '@sentinez/proto/sentinez/apps/analytic/v1/recap';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@sentinez/ui/components/select';
import { CardGrid } from '@/components/card-grid';
import { EmptyBox } from '@/components/empty-box';
import {
  PageLayout,
  PageLayoutContent,
  PageLayoutHeader,
  PageLayoutToolbar,
} from '@/components/page-layout';
import { RefreshButton } from '@/components/refresh-button';
import { useApi } from '@/hooks/use-api';
import { useTenantId } from '@/hooks/use-tenant-id';
import { listRecaps } from '@/lib/api/analytic';
import { useRouter } from '@/lib/navigation';
import { FIRST_RECAP_YEAR, monthStart, recapYearOf } from '@/lib/recap';
import {
  LockedRecapCard,
  RecapActivity,
  RecapCard,
  RecapCardSkeleton,
  dayPointsOf,
  ShareMonth,
  ShareYearCard,
  YEAR_CARD_CLASS,
  usePeriodLabel,
} from './components';

const MONTHS = Array.from({ length: 12 }, (_, month) => month);
// The cards of a year: its months, then the year
const CARDS = MONTHS.length + 1;

/** The recaps of the tenant over a year: a card per month, then the one of the year */
export default function View({ year: param }: { year?: string }) {
  const t = useTranslations('Recap');
  const router = useRouter();
  const now = useNow();
  const [tenantId] = useTenantId();
  const current = now.getUTCFullYear();
  const year = recapYearOf(param, current);
  const { data, isLoading, error, refresh } = useApi(
    listRecaps,
    // unknown while rendering on the server
    tenantId ? { tenantIds: [tenantId], year } : null,
  );
  const loading = isLoading || !tenantId;
  const years = Array.from({ length: current - FIRST_RECAP_YEAR + 1 }, (_, i) => current - i);

  return (
    <PageLayout>
      <PageLayoutHeader title={t('title')} subtitle={t('subtitle')} />
      <PageLayoutContent size="full">
        <div className="w-full">
          <PageLayoutToolbar>
            <Select
              value={String(year)}
              onValueChange={(v) => router.replace(`?year=${v}`, { scroll: false })}
            >
              <SelectTrigger className="w-28" aria-label={t('year')}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent position="popper" align="start">
                {years.map((y) => (
                  <SelectItem key={y} value={String(y)}>
                    {y}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <RefreshButton loading={loading} onRefresh={() => void refresh()} />
          </PageLayoutToolbar>
          {!loading && error ? (
            <EmptyBox>{t('loadFailed')}</EmptyBox>
          ) : (
            <CardGrid busy={loading}>
              {loading ? (
                Array.from({ length: CARDS }, (_, i) => (
                  <RecapCardSkeleton
                    key={i}
                    className={i === CARDS - 1 ? YEAR_CARD_CLASS : undefined}
                  />
                ))
              ) : (
                <YearCards tenantId={tenantId} year={year} recaps={data?.recaps ?? []} now={now} />
              )}
            </CardGrid>
          )}
        </div>
      </PageLayoutContent>
    </PageLayout>
  );
}

function YearCards({
  tenantId,
  year,
  recaps,
  now,
}: {
  tenantId: string;
  year: number;
  recaps: Recap[];
  now: Date;
}) {
  const t = useTranslations('Recap');
  const label = usePeriodLabel();
  const byMonth = new Map(recaps.map((r) => [r.periodStart?.getUTCMonth(), r]));
  const yearEnd = monthStart(year, 12);
  // its last month has a recap once the year is over
  const yearOver = now >= yearEnd || byMonth.has(11);
  const yearTitle = t('yearTitle', { year: String(year) });
  const sum = (of: (r: Recap) => number | undefined) =>
    recaps.reduce((total, r) => total + (of(r) ?? 0), 0);

  const requests = sum((r) => r.summary?.traffic?.requests);

  return (
    <>
      {MONTHS.map((month) => {
        const title = label.month(monthStart(year, month));
        const recap = byMonth.get(month);
        if (!recap) {
          return (
            <LockedRecapCard
              key={month}
              title={title}
              end={monthStart(year, month + 1)}
              now={now}
            />
          );
        }
        const { traffic, security } = recap.summary ?? {};
        return (
          <RecapCard
            key={month}
            title={title}
            action={<ShareMonth recap={recap} compact />}
            href={`/d/analytic/recap/${encodeURIComponent(recap.id)}`}
            figures={[
              { label: t('requests'), value: traffic?.requests ?? 0 },
              { label: t('visitors'), value: traffic?.uniqueVisitors ?? 0 },
              { label: t('blocked'), value: security?.blocked ?? 0 },
            ]}
            activity={
              <RecapActivity points={dayPointsOf(recap.summary)} year={year} month={month} />
            }
          />
        );
      })}
      {yearOver && recaps.length > 0 ? (
        <RecapCard
          className={YEAR_CARD_CLASS}
          title={yearTitle}
          action={requests > 0 && <ShareYearCard tenantId={tenantId} year={year} />}
          href={`/d/analytic/recap/year/${year}`}
          figures={[
            { label: t('requests'), value: requests },
            { label: t('blocked'), value: sum((r) => r.summary?.security?.blocked) },
            { label: t('monthsCovered'), value: recaps.length },
          ]}
          activity={
            <RecapActivity points={recaps.flatMap((r) => dayPointsOf(r.summary))} year={year} />
          }
        />
      ) : (
        <LockedRecapCard className={YEAR_CARD_CLASS} title={yearTitle} end={yearEnd} now={now} />
      )}
    </>
  );
}

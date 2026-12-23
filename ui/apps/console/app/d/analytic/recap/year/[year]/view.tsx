'use client';

import { useMemo } from 'react';
import { useFormatter, useTranslations } from 'next-intl';

import { ChartUnit } from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import type { RecapMonth, YearRecap } from '@sentinez/proto/sentinez/apps/analytic/v1/recap';
import IsLoading from '@sentinez/ui/components/common/loading';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@sentinez/ui/components/table';
import { CompactNumber } from '@/components/compact-number';
import { useChartLabels } from '@/components/dashboard/use-chart-labels';
import { EmptyBox } from '@/components/empty-box';
import { NameLink } from '@/components/hover-link';
import { PageLayout, PageLayoutContent, PageLayoutHeader } from '@/components/page-layout';
import { useApi } from '@/hooks/use-api';
import { useTenantId } from '@/hooks/use-tenant-id';
import { getYearRecap } from '@/lib/api/analytic';
import { peakOf } from '@/lib/number';
import { monthStart } from '@/lib/recap';
import {
  RecapChart,
  RecapFigure,
  type RecapPoint,
  RecapSection,
  RecapSections,
  RecapStat,
  ShareYear,
  monthPointsOf,
  StatGrid,
  usePeriodLabel,
} from '../../components';

/** The recap of a year, made of those of its months */
export default function View({ year }: { year: number }) {
  const t = useTranslations('Recap');
  const [tenantId] = useTenantId();
  const { data, isLoading } = useApi(getYearRecap, tenantId ? { tenantId, year } : null);
  const recap = data?.recap;

  if (isLoading || !tenantId) return <IsLoading />;
  return (
    <PageLayout>
      <PageLayoutHeader title={t('yearTitle', { year: String(year) })} subtitle={t('yearSubtitle')}>
        {recap && <ShareYear recap={recap} />}
      </PageLayoutHeader>
      <PageLayoutContent>
        {recap ? <YearSections recap={recap} /> : <EmptyBox>{t('notFound')}</EmptyBox>}
      </PageLayoutContent>
    </PageLayout>
  );
}

function YearSections({ recap }: { recap: YearRecap }) {
  const t = useTranslations('Recap');
  const format = useFormatter();
  const label = usePeriodLabel();
  const { months, missingMonths, year } = recap;
  const labels = useChartLabels();
  const { requests, visitors, blocked, latency } = useMemo(
    () => ({
      requests: monthPointsOf(months, (m) => m.requests),
      visitors: monthPointsOf(months, (m) => m.uniqueVisitors),
      blocked: monthPointsOf(months, (m) => m.blocked),
      latency: monthPointsOf(months, (m) => m.originP95Micros),
    }),
    [months],
  );
  const byMonth = (name: string, points: RecapPoint[], format?: (value: number) => string) => (
    <RecapFigure title={t('byMonth', { name })}>
      <RecapChart points={points} label={name} labelOf={label.shortMonth} format={format} />
    </RecapFigure>
  );
  const missing = missingMonths.map((m) => label.month(monthStart(year, m - 1)));

  return (
    <>
      {missing.length > 0 && (
        <p className="rounded-md border border-dashed p-3 text-sm text-muted-foreground">
          {t('missingMonths', { months: format.list(missing) })}
        </p>
      )}
      <RecapSection title={t('peaks')}>
        <StatGrid>
          <Peak label={t('peakRequests')} months={months} of={(m) => m.requests} />
          <Peak label={t('peakVisitors')} months={months} of={(m) => m.uniqueVisitors} />
          <Peak label={t('peakBlocked')} months={months} of={(m) => m.blocked} />
        </StatGrid>
      </RecapSection>
      <RecapSections
        summary={recap.summary}
        year={recap}
        charts={{
          traffic: byMonth(t('requests'), requests),
          trafficAside: byMonth(t('visitors'), visitors),
          security: byMonth(t('blocked'), blocked),
          delivery: byMonth(t('originP95'), latency, (n) =>
            labels.number(n, ChartUnit.CHART_UNIT_MICROSECONDS),
          ),
        }}
      />
      <RecapSection title={t('months')}>
        <MonthsTable months={months} />
      </RecapSection>
    </>
  );
}

// The month of the greatest number, and that number
function Peak({
  label,
  months,
  of,
}: {
  label: string;
  months: RecapMonth[];
  of: (m: RecapMonth) => number;
}) {
  const labels = useChartLabels();
  const { month } = usePeriodLabel();
  const peak = peakOf(months, of);
  return (
    <RecapStat
      label={label}
      value={peak ? month(peak.periodStart) : '—'}
      note={peak ? labels.number(of(peak), ChartUnit.CHART_UNIT_UNSPECIFIED) : undefined}
    />
  );
}

function MonthsTable({ months }: { months: RecapMonth[] }) {
  const t = useTranslations('Recap');
  const labels = useChartLabels();
  const { month } = usePeriodLabel();

  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{t('month')}</TableHead>
          <TableHead className="text-right">{t('requests')}</TableHead>
          <TableHead className="text-right">{t('visitors')}</TableHead>
          <TableHead className="text-right">{t('blocked')}</TableHead>
          <TableHead className="text-right">{t('originP95')}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {months.map((m) => (
          <TableRow key={m.id}>
            <TableCell>
              <NameLink href={`/d/analytic/recap/${encodeURIComponent(m.id)}`}>
                {month(m.periodStart)}
              </NameLink>
            </TableCell>
            {[m.requests, m.uniqueVisitors, m.blocked].map((value, i) => (
              <TableCell key={i} className="text-right tabular-nums">
                <CompactNumber value={value} />
              </TableCell>
            ))}
            <TableCell className="text-right tabular-nums">
              {m.originP95Micros > 0
                ? labels.number(m.originP95Micros, ChartUnit.CHART_UNIT_MICROSECONDS)
                : '—'}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

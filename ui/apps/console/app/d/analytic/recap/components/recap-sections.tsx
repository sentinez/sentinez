'use client';

import type { ReactNode } from 'react';
import { useFormatter, useTranslations } from 'next-intl';

import { ChartUnit } from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import type { FieldValue } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import type { RecapSummary } from '@sentinez/proto/sentinez/apps/analytic/v1/recap';
import { CacheStatus, WaitingRoomOutcome } from '@sentinez/proto/sentinez/types/delivery/v1/event';
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@sentinez/ui/components/card';
import { STATUS_COLORS } from '@/components/event-explorer/status';
import { useChartLabels } from '@/components/dashboard/use-chart-labels';
import { CompactNumber } from '@/components/compact-number';
import { OTHER_COLOR, SERIES_COLORS } from '@/lib/chart';
import { SHARE_FORMAT } from '@/lib/number';
import { hitRateOf, latencyOf, partsOf, shareOf, useCountryName } from './figures';
import { RecapFigure } from './recap-figure';
import { RecapStat, StatGrid } from './recap-stat';
import { ShareChart } from './share-chart';

/** A titled block of a recap */
export function RecapSection({
  title,
  description,
  children,
}: {
  title: string;
  description?: string;
  children: ReactNode;
}) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>{title}</CardTitle>
        {description && <CardDescription>{description}</CardDescription>}
      </CardHeader>
      <CardContent className="flex flex-col gap-6">{children}</CardContent>
    </Card>
  );
}

// The most frequent values of a field, each over a bar of its share of the first
function TopList({
  title,
  values,
  labelOf = (value) => value,
}: {
  title: string;
  values: FieldValue[];
  labelOf?: (value: string) => string;
}) {
  const t = useTranslations('Recap');
  const most = Math.max(1, ...values.map((v) => v.total));

  return (
    <RecapFigure title={title}>
      {values.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t('noData')}</p>
      ) : (
        <ol className="flex flex-col gap-1">
          {values.map((v) => (
            <li key={v.value} className="relative flex justify-between gap-3 px-2 py-1 text-sm">
              <span
                aria-hidden
                className="absolute inset-y-0 left-0 rounded-sm bg-muted"
                style={{ width: `${(v.total / most) * 100}%` }}
              />
              <span className="relative truncate" title={v.value}>
                {labelOf(v.value)}
              </span>
              <CompactNumber value={v.total} className="relative shrink-0 tabular-nums" />
            </li>
          ))}
        </ol>
      )}
    </RecapFigure>
  );
}

const CHARTS_CLASS = 'grid gap-6 md:grid-cols-2';
const TOPS_CLASS = 'grid gap-6 md:grid-cols-2 lg:grid-cols-3';

interface Props {
  summary: RecapSummary | undefined;
  /** Of the month before, to compare with */
  previous?: RecapSummary;
  /** Of a year: its months are added, their visitors averaged, their tops merged */
  year?: { avgUniqueVisitors: number };
  /** The charts over time: those the days of a month, or the months of a year, give */
  charts: {
    traffic: ReactNode;
    /** Beside the statuses of the requests */
    trafficAside: ReactNode;
    security?: ReactNode;
    delivery?: ReactNode;
  };
}

/** The traffic, the security and the delivery of a recap */
export function RecapSections({ summary, previous, year, charts }: Props) {
  const t = useTranslations('Recap');
  const format = useFormatter();
  const labels = useChartLabels();
  const countryName = useCountryName();

  const { traffic, security, delivery } = partsOf(summary);
  const before = previous && partsOf(previous);

  const percent = (share: number | null) =>
    share === null ? '—' : format.number(share, SHARE_FORMAT);
  const stat = (
    label: string,
    current: number | null,
    last: number | null | undefined,
    {
      unit = ChartUnit.CHART_UNIT_UNSPECIFIED,
      ...options
    }: { unit?: ChartUnit; note?: string; lowerIsBetter?: boolean } = {},
  ) => (
    <RecapStat
      label={label}
      value={current === null ? '—' : labels.number(current, unit)}
      title={
        current !== null && unit !== ChartUnit.CHART_UNIT_MICROSECONDS
          ? format.number(current)
          : undefined
      }
      current={current}
      previous={last}
      {...options}
    />
  );
  const { CHART_UNIT_BYTES: bytes, CHART_UNIT_MICROSECONDS: micros } = ChartUnit;
  // Fewer attacks, or visitors queued, are better
  const fewer = { lowerIsBetter: true };
  const ofRequests = (n: number) =>
    t('ofRequests', { share: percent(shareOf(n, traffic.requests)) });
  const approximate = year ? t('approximate') : undefined;

  const part = (id: string, label: string, value: number, color: string) => ({
    id,
    label,
    // the parts left of a total are never negative
    value: Math.max(0, value),
    color,
  });
  const { clientErrors, serverErrors } = traffic;
  const { secruleEvents, secratelimitEvents, secrulesetEvents, blocked } = security;
  const events = secruleEvents + secratelimitEvents + secrulesetEvents;
  const [first, second, third] = SERIES_COLORS;
  const responses = [
    part(
      'ok',
      t('withoutError'),
      traffic.requests - clientErrors - serverErrors,
      STATUS_COLORS.s2xx,
    ),
    part('clientErrors', t('clientErrors'), clientErrors, STATUS_COLORS.s4xx),
    part('serverErrors', t('serverErrors'), serverErrors, STATUS_COLORS.s5xx),
  ];
  const detections = [
    part('secRules', t('secRules'), secruleEvents, first),
    part('rateLimits', t('rateLimits'), secratelimitEvents, second),
    part('rulesets', t('rulesets'), secrulesetEvents, third),
  ];
  const outcomes = [
    part('blocked', t('blocked'), blocked, STATUS_COLORS.s5xx),
    part('notBlocked', t('notBlocked'), events - blocked, OTHER_COLOR),
  ];
  const cache = [
    part(
      'hits',
      labels.value('cache_status', String(CacheStatus.CACHE_STATUS_HIT)),
      delivery.cacheHits,
      first,
    ),
    part(
      'misses',
      labels.value('cache_status', String(CacheStatus.CACHE_STATUS_MISS)),
      delivery.cacheMisses,
      second,
    ),
    part(
      'bypasses',
      labels.value('cache_status', String(CacheStatus.CACHE_STATUS_BYPASS)),
      delivery.cacheBypasses,
      OTHER_COLOR,
    ),
  ];
  const waitingRoom = [
    part(
      'admitted',
      labels.value('outcome', String(WaitingRoomOutcome.WAITING_ROOM_OUTCOME_ADMITTED)),
      delivery.waitingroomAdmitted,
      first,
    ),
    part(
      'queued',
      labels.value('outcome', String(WaitingRoomOutcome.WAITING_ROOM_OUTCOME_QUEUED)),
      delivery.waitingroomQueued,
      second,
    ),
  ];

  return (
    <>
      <RecapSection title={t('traffic')} description={approximate}>
        <StatGrid>
          {stat(t('requests'), traffic.requests, before?.traffic.requests)}
          {year
            ? stat(t('avgVisitors'), year.avgUniqueVisitors, undefined)
            : stat(t('visitors'), traffic.uniqueVisitors, before?.traffic.uniqueVisitors)}
          {stat(t('clientErrors'), traffic.clientErrors, before?.traffic.clientErrors, {
            note: ofRequests(traffic.clientErrors),
            lowerIsBetter: true,
          })}
          {stat(t('serverErrors'), traffic.serverErrors, before?.traffic.serverErrors, {
            note: ofRequests(traffic.serverErrors),
            lowerIsBetter: true,
          })}
          {stat(t('responseBytes'), traffic.responseBytes, before?.traffic.responseBytes, {
            unit: bytes,
          })}
        </StatGrid>
        {charts.traffic}
        <div className={CHARTS_CLASS}>
          <ShareChart title={t('responses')} parts={responses} />
          {charts.trafficAside}
        </div>
        <div className={TOPS_CLASS}>
          <TopList title={t('topHosts')} values={traffic.topHosts} />
          <TopList title={t('topCountries')} values={traffic.topCountries} labelOf={countryName} />
        </div>
      </RecapSection>

      <RecapSection title={t('security')} description={approximate}>
        <StatGrid>
          {stat(t('blocked'), security.blocked, before?.security.blocked, fewer)}
          {stat(t('secRules'), security.secruleEvents, before?.security.secruleEvents, fewer)}
          {stat(
            t('rateLimits'),
            security.secratelimitEvents,
            before?.security.secratelimitEvents,
            fewer,
          )}
          {stat(t('rulesets'), security.secrulesetEvents, before?.security.secrulesetEvents, fewer)}
        </StatGrid>
        {charts.security}
        <div className={CHARTS_CLASS}>
          <ShareChart title={t('detectedBy')} parts={detections} />
          <ShareChart title={t('outcome')} parts={outcomes} />
        </div>
        <div className={TOPS_CLASS}>
          <TopList title={t('topIps')} values={security.topIps} />
          <TopList title={t('topSecRules')} values={security.topSecrules} />
          <TopList title={t('topRulesetRules')} values={security.topRulesetRules} />
        </div>
      </RecapSection>

      <RecapSection title={t('delivery')}>
        <StatGrid>
          <RecapStat
            label={t('cacheHitRate')}
            value={percent(hitRateOf(delivery))}
            current={hitRateOf(delivery)}
            previous={before && hitRateOf(before.delivery)}
          />
          {stat(t('originRequests'), delivery.originRequests, before?.delivery.originRequests)}
          {stat(
            t('originAvg'),
            latencyOf(delivery, delivery.originAvgMicros),
            before && latencyOf(before.delivery, before.delivery.originAvgMicros),
            { unit: micros, lowerIsBetter: true },
          )}
          {stat(
            t(year ? 'originP95Slowest' : 'originP95'),
            latencyOf(delivery, delivery.originP95Micros),
            before && latencyOf(before.delivery, before.delivery.originP95Micros),
            { unit: micros, lowerIsBetter: true },
          )}
          {stat(
            t('roomAdmitted'),
            delivery.waitingroomAdmitted,
            before?.delivery.waitingroomAdmitted,
          )}
          {stat(
            t('roomQueued'),
            delivery.waitingroomQueued,
            before?.delivery.waitingroomQueued,
            fewer,
          )}
        </StatGrid>
        {charts.delivery}
        <div className={CHARTS_CLASS}>
          <ShareChart title={t('cache')} parts={cache} />
          <ShareChart title={t('waitingRoom')} parts={waitingRoom} />
        </div>
      </RecapSection>
    </>
  );
}

'use client';

import { useMemo } from 'react';
import { useFormatter, useTranslations } from 'next-intl';

import { ChartUnit } from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import type { RecapSummary } from '@sentinez/proto/sentinez/apps/analytic/v1/recap';
import { useChartLabels } from '@/components/dashboard/use-chart-labels';
import { compactBytes, compactNumber, peakOf, SHARE_FORMAT } from '@/lib/number';
import { hitRateOf, latencyOf, partsOf, useCountryName } from '../figures';
import type { RecapPoint } from '../recap-chart';

export interface SlideStat {
  label: string;
  value: string;
}

/** A line of a ranking: share, of the greatest one, is the length of its bar */
export interface SlideRow extends SlideStat {
  share: number;
}

interface SlideBase {
  /** The period of the recap */
  period: string;
  headline: string;
}

/** What an image tells, its texts ready to be drawn */
export type Slide = SlideBase &
  (
    | { kind: 'summary'; bars: number[]; stats: SlideStat[] }
    | { kind: 'traffic'; value: string; bars: number[]; note: string }
    | { kind: 'security'; value: string; rowsTitle: string; rows: SlideRow[] }
    | { kind: 'delivery'; value: string; share: number; stats: SlideStat[] }
    | { kind: 'countries'; rows: SlideRow[] }
  );

export type SlideKind = Slide['kind'];

/** The slides of a recap, in the order useSlides makes them */
export const SLIDE_KINDS: SlideKind[] = ['summary', 'traffic', 'security', 'delivery', 'countries'];

const TOP_COUNTRIES = 5;

const rowsOf = (rows: { label: string; total: number }[]): SlideRow[] => {
  const most = Math.max(1, ...rows.map((r) => r.total));
  return rows.map((r) => ({
    label: r.label,
    value: compactNumber(r.total),
    share: r.total / most,
  }));
};

export interface SlidesSource {
  summary: RecapSummary | undefined;
  /** "November 2026", or "2026" */
  period: string;
  /** The requests of the days of a month, or of the months of a year */
  points: RecapPoint[];
  /** The name of a point */
  labelOf: (time: Date) => string;
  /** Of a year: the monthly mean, as its visitors can not be added */
  avgUniqueVisitors?: number;
}

/**
 * The images a recap can be shared as; those without data are left out. They
 * leave the console: totals and countries only, never a domain, an IP address
 * or a rule.
 */
export function useSlides(source: SlidesSource): Slide[] {
  const { summary, period, points, labelOf, avgUniqueVisitors } = source;
  const t = useTranslations('Recap');
  const format = useFormatter();
  const labels = useChartLabels();
  const countryName = useCountryName();

  return useMemo(() => {
    const { traffic, security, delivery } = partsOf(summary);

    const ofYear = avgUniqueVisitors !== undefined;
    const bars = points.map((p) => p.value);
    const peak = peakOf(points, (p) => p.value);
    const hitRate = hitRateOf(delivery);
    const percent = (share: number) => format.number(share, SHARE_FORMAT);
    const latency = (micros: number) => {
      const value = latencyOf(delivery, micros);
      return value === null ? '—' : labels.number(value, ChartUnit.CHART_UNIT_MICROSECONDS);
    };
    const visitors = {
      label: t(ofYear ? 'share.monthlyVisitors' : 'visitors'),
      value: compactNumber(avgUniqueVisitors ?? traffic.uniqueVisitors),
    };
    const served = { label: t('responseBytes'), value: compactBytes(traffic.responseBytes) };
    const countries = traffic.topCountries
      .slice(0, TOP_COUNTRIES)
      .map((c) => ({ label: countryName(c.value), total: c.total }));

    const slides: Slide[] = [
      {
        kind: 'summary',
        period,
        headline: t('share.summaryHeadline'),
        bars,
        stats: [
          { label: t('requests'), value: compactNumber(traffic.requests) },
          visitors,
          { label: t('blocked'), value: compactNumber(security.blocked) },
          { label: t('cacheHitRate'), value: hitRate === null ? '—' : percent(hitRate) },
          served,
          { label: t('share.topCountry'), value: countries[0]?.label ?? '—' },
        ],
      },
      {
        kind: 'traffic',
        period,
        value: compactNumber(traffic.requests),
        headline: t('share.trafficHeadline'),
        bars,
        note: peak?.time
          ? t(ofYear ? 'share.busiestMonth' : 'share.busiestDay', {
              time: labelOf(peak.time),
              requests: compactNumber(peak.value),
            })
          : '',
      },
    ];
    if (security.blocked > 0) {
      slides.push({
        kind: 'security',
        period,
        value: compactNumber(security.blocked),
        headline: t('share.securityHeadline'),
        rowsTitle: t('detectedBy'),
        rows: rowsOf([
          { label: t('secRules'), total: security.secruleEvents },
          { label: t('rateLimits'), total: security.secratelimitEvents },
          { label: t('rulesets'), total: security.secrulesetEvents },
        ]),
      });
    }
    if (hitRate !== null && hitRate > 0) {
      slides.push({
        kind: 'delivery',
        period,
        value: percent(hitRate),
        headline: t('share.deliveryHeadline'),
        share: hitRate,
        stats: [
          served,
          { label: t('originAvg'), value: latency(delivery.originAvgMicros) },
          {
            label: t(ofYear ? 'share.slowestP95' : 'originP95'),
            value: latency(delivery.originP95Micros),
          },
        ],
      });
    }
    if (countries.length > 0) {
      slides.push({
        kind: 'countries',
        period,
        headline: t('share.countriesHeadline'),
        rows: rowsOf(countries),
      });
    }
    return slides;
  }, [summary, period, points, labelOf, avgUniqueVisitors, t, format, labels, countryName]);
}

/** Every text of an image, for who can not see it, and to load its glyphs */
export function textOf(slide: Slide): string {
  const texts = [slide.period];
  if ('value' in slide) texts.push(slide.value);
  texts.push(slide.headline);
  if ('note' in slide) texts.push(slide.note);
  if ('rowsTitle' in slide) texts.push(slide.rowsTitle);
  const pairs = 'stats' in slide ? slide.stats : 'rows' in slide ? slide.rows : [];
  return [...texts, ...pairs.map((p) => `${p.label}: ${p.value}`)].filter(Boolean).join('. ');
}

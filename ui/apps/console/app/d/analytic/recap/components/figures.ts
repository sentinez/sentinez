'use client';

import { useMemo } from 'react';
import { useLocale } from 'next-intl';

import {
  RecapDelivery,
  type RecapMonth,
  RecapSecurity,
  type RecapSummary,
  RecapTraffic,
} from '@sentinez/proto/sentinez/apps/analytic/v1/recap';
import type { RecapPoint } from './recap-chart';

// ---- What is read out of the numbers of a recap ----

/** The parts of a summary, those the API left out at 0 */
export const partsOf = (summary: RecapSummary | undefined) => ({
  traffic: RecapTraffic.fromPartial(summary?.traffic ?? {}),
  security: RecapSecurity.fromPartial(summary?.security ?? {}),
  delivery: RecapDelivery.fromPartial(summary?.delivery ?? {}),
});

/** The requests of each day of a month */
export const dayPointsOf = (summary: RecapSummary | undefined): RecapPoint[] =>
  (summary?.traffic?.days ?? []).map((d) => ({ time: d.day, value: d.requests }));

/** A number of each month of a year */
export const monthPointsOf = (
  months: RecapMonth[],
  valueOf: (m: RecapMonth) => number,
): RecapPoint[] => months.map((m) => ({ time: m.periodStart, value: valueOf(m) }));

/** part of total, null of nothing */
export const shareOf = (part: number, total: number) => (total > 0 ? part / total : null);

export const hitRateOf = (d: RecapDelivery) =>
  shareOf(d.cacheHits, d.cacheHits + d.cacheMisses + d.cacheBypasses);

/** The latency of no request is not 0 */
export const latencyOf = (d: RecapDelivery, micros: number) =>
  d.originRequests > 0 ? micros : null;

/** The name of a country code; the code itself when it is none */
export function useCountryName() {
  const locale = useLocale();
  return useMemo(() => {
    const names = new Intl.DisplayNames([locale], { type: 'region' });
    return (code: string) => {
      try {
        return names.of(code) ?? code;
      } catch {
        return code;
      }
    };
  }, [locale]);
}

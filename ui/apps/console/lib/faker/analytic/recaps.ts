import type { FieldValue } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import {
  type GetRecapResponse,
  type ListRecapsRequest,
  Recap,
  type RecapSummary,
  YearRecap,
} from '@sentinez/proto/sentinez/apps/analytic/v1/recap';
import { DAY_MILLIS } from '@/lib/api/analytic/common';
import { sampleRandom } from '@/lib/faker/random';
import { monthStart } from '@/lib/recap';

// ---- The sample recaps: a month that is over has one, but the first months of
// FIRST_YEAR, a year that is over for the page of a year ----

const FIRST_YEAR = 2025;
const FIRST_MONTH = 2;

const ID_PREFIX = 'rcp_sample_';

// The values of a top, each about 6 tenths of the one before, of total events
function topOf(values: readonly string[], total: number): FieldValue[] {
  return values.map((value, i) => {
    const share = 0.45 * 0.6 ** i;
    return { value, total: Math.round(total * share), share };
  });
}

function summaryOf(year: number, month: number): RecapSummary {
  const random = sampleRandom(`recap|${year}|${month}`);
  const around = (n: number) => Math.round(n * (0.7 + 0.6 * random()));
  const dayCount = monthStart(year, month + 1).getTime() - monthStart(year, month).getTime();
  const days = Array.from({ length: dayCount / DAY_MILLIS }, (_, i) => ({
    day: new Date(Date.UTC(year, month, i + 1)),
    requests: around(42_000),
  }));
  const requests = days.reduce((sum, d) => sum + d.requests, 0);
  const secruleEvents = around(18_000);
  const secratelimitEvents = around(6_000);
  const secrulesetEvents = around(4_000);

  return {
    traffic: {
      requests,
      uniqueVisitors: around(61_000),
      clientErrors: Math.round(requests * 0.04),
      serverErrors: Math.round(requests * 0.004),
      responseBytes: requests * 18_400,
      topHosts: topOf(['shop.example.com', 'api.example.com', 'www.example.com'], requests),
      topCountries: topOf(['VN', 'US', 'SG', 'JP', 'DE'], requests),
      days,
    },
    security: {
      secruleEvents,
      secratelimitEvents,
      secrulesetEvents,
      blocked: Math.round(secruleEvents * 0.6) + secratelimitEvents + secrulesetEvents,
      topIps: topOf(['203.0.113.7', '198.51.100.23', '192.0.2.91'], secruleEvents),
      topSecrules: topOf(['srule_sample_admin', 'srule_sample_bots'], secruleEvents),
      topRulesetRules: topOf(['942100', '941100', '930120'], secrulesetEvents),
    },
    delivery: {
      cacheHits: Math.round(requests * 0.52),
      cacheMisses: Math.round(requests * 0.11),
      cacheBypasses: Math.round(requests * 0.05),
      originRequests: Math.round(requests * 0.44),
      originAvgMicros: around(48_000),
      originP95Micros: around(210_000),
      waitingroomAdmitted: around(3_200),
      waitingroomQueued: around(450),
    },
  };
}

// The recap of a month (from 0), undefined when it has none
function recapOf(year: number, month: number, tenantId: string): Recap | undefined {
  const periodStart = monthStart(year, month);
  const periodEnd = monthStart(year, month + 1);
  if (periodStart < monthStart(FIRST_YEAR, FIRST_MONTH) || periodEnd > new Date()) return undefined;
  return Recap.fromPartial({
    id: `${ID_PREFIX}${periodStart.toISOString().slice(0, 7)}`,
    tenantId,
    periodStart,
    periodEnd,
    summary: summaryOf(periodStart.getUTCFullYear(), periodStart.getUTCMonth()),
  });
}

const recapsOfYear = (year: number, tenantId = '') =>
  Array.from({ length: 12 }, (_, month) => recapOf(year, month, tenantId)).filter(
    (r) => r !== undefined,
  );

/** The recaps of the year of req, of every one without; the latest first */
export function sampleRecaps(req: ListRecapsRequest): Recap[] {
  const last = new Date().getUTCFullYear();
  const years = req.year
    ? [req.year]
    : Array.from({ length: last - FIRST_YEAR + 1 }, (_, i) => FIRST_YEAR + i);
  return years.flatMap((year) => recapsOfYear(year, req.tenantIds[0])).reverse();
}

/** The recap of id, and the one of the month before */
export function sampleRecap(id: string): GetRecapResponse {
  const [year = 0, month = 0] = id.replace(ID_PREFIX, '').split('-').map(Number);
  return { recap: recapOf(year, month - 1, ''), previous: recapOf(year, month - 2, '') };
}

const sumOf = (recaps: Recap[], of: (s: RecapSummary) => number | undefined) =>
  recaps.reduce((sum, r) => sum + ((r.summary && of(r.summary)) ?? 0), 0);

/** The recap of a year, of the recaps of its months */
export function sampleYearRecap(year: number): YearRecap {
  const recaps = recapsOfYear(year);
  const requests = sumOf(recaps, (s) => s.traffic?.requests);
  const secruleEvents = sumOf(recaps, (s) => s.security?.secruleEvents);
  const secrulesetEvents = sumOf(recaps, (s) => s.security?.secrulesetEvents);
  const first = recaps[0]?.summary;
  const retotal = (values: FieldValue[] = [], total: number) =>
    topOf(
      values.map((v) => v.value),
      total,
    );
  const months = recaps.map((r) => ({
    id: r.id,
    periodStart: r.periodStart,
    requests: r.summary?.traffic?.requests ?? 0,
    uniqueVisitors: r.summary?.traffic?.uniqueVisitors ?? 0,
    blocked: r.summary?.security?.blocked ?? 0,
    originP95Micros: r.summary?.delivery?.originP95Micros ?? 0,
  }));
  const present = new Set(months.map((m) => (m.periodStart?.getUTCMonth() ?? -1) + 1));

  return YearRecap.fromPartial({
    year,
    months,
    missingMonths: Array.from({ length: 12 }, (_, i) => i + 1).filter((m) => !present.has(m)),
    avgUniqueVisitors: Math.round(
      sumOf(recaps, (s) => s.traffic?.uniqueVisitors) / Math.max(1, recaps.length),
    ),
    summary: {
      traffic: {
        requests,
        clientErrors: sumOf(recaps, (s) => s.traffic?.clientErrors),
        serverErrors: sumOf(recaps, (s) => s.traffic?.serverErrors),
        responseBytes: sumOf(recaps, (s) => s.traffic?.responseBytes),
        topHosts: retotal(first?.traffic?.topHosts, requests),
        topCountries: retotal(first?.traffic?.topCountries, requests),
      },
      security: {
        secruleEvents,
        secrulesetEvents,
        secratelimitEvents: sumOf(recaps, (s) => s.security?.secratelimitEvents),
        blocked: sumOf(recaps, (s) => s.security?.blocked),
        topIps: retotal(first?.security?.topIps, secruleEvents),
        topSecrules: retotal(first?.security?.topSecrules, secruleEvents),
        topRulesetRules: retotal(first?.security?.topRulesetRules, secrulesetEvents),
      },
      delivery: {
        cacheHits: sumOf(recaps, (s) => s.delivery?.cacheHits),
        cacheMisses: sumOf(recaps, (s) => s.delivery?.cacheMisses),
        cacheBypasses: sumOf(recaps, (s) => s.delivery?.cacheBypasses),
        originRequests: sumOf(recaps, (s) => s.delivery?.originRequests),
        originAvgMicros: Math.round(
          sumOf(recaps, (s) => s.delivery?.originAvgMicros) / Math.max(1, recaps.length),
        ),
        originP95Micros: Math.max(0, ...months.map((m) => m.originP95Micros)),
        waitingroomAdmitted: sumOf(recaps, (s) => s.delivery?.waitingroomAdmitted),
        waitingroomQueued: sumOf(recaps, (s) => s.delivery?.waitingroomQueued),
      },
    },
  });
}

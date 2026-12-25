// The calendar of the recaps: months and years in UTC, as the API cuts them.

import { DAY_MILLIS } from '@/lib/api/analytic/common';

/** The first year with recaps: they started in it */
export const FIRST_RECAP_YEAR = 2026;

/** The start of a month, from 0; 12 is the January after */
export const monthStart = (year: number, month: number) => new Date(Date.UTC(year, month, 1));

/** The year ?year= asks, the current one without a valid one */
export function recapYearOf(param: string | undefined, current: number): number {
  const year = Number(param);
  return Number.isInteger(year) && year >= FIRST_RECAP_YEAR && year <= current ? year : current;
}

/**
 * Why a period without a recap has none: it is not over (upcoming), it just
 * ended and its recap is made within the day (preparing), or it has no data.
 */
export function missingReason(end: Date, now: Date): 'upcoming' | 'preparing' | 'noData' {
  if (now < end) return 'upcoming';
  return now.getTime() - end.getTime() < DAY_MILLIS ? 'preparing' : 'noData';
}

/** The day of the week in UTC, from 0 on Monday */
export const weekdayOf = (day: Date) => (day.getUTCDay() + 6) % 7;

/**
 * The level of a day (its start, in ms) among the days of points: 0 without
 * requests, else 1 to 4, the quarter of the days with requests it falls in.
 */
export function activityLevels(points: readonly { time?: Date; value: number }[]) {
  const values = new Map(points.map((p) => [p.time?.getTime(), p.value]));
  const sorted = [...values.values()].filter((v) => v > 0).sort((a, b) => a - b);
  const quartiles = [0.25, 0.5, 0.75].map((q) => sorted[Math.floor(q * sorted.length)] ?? 0);
  return (time: number) => {
    const value = values.get(time) ?? 0;
    return value > 0 ? 1 + quartiles.filter((q) => value >= q).length : 0;
  };
}

/**
 * The mean of the requests of each day of the week, Monday first; the days are
 * those of one month, in UTC. time is a day of that weekday, to name it.
 */
export function weekdayMeans(days: readonly { day?: Date; requests: number }[]) {
  const weekdays = Array.from({ length: 7 }, () => ({
    sum: 0,
    count: 0,
    time: undefined as Date | undefined,
  }));
  for (const { day, requests } of days) {
    const weekday = day && weekdays[weekdayOf(day)];
    if (!weekday) continue;
    weekday.sum += requests;
    weekday.count++;
    weekday.time ??= day;
  }
  return weekdays
    .filter((w) => w.count > 0)
    .map((w) => ({ time: w.time, value: Math.round(w.sum / w.count) }));
}

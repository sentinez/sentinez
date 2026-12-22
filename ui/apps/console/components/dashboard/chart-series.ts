import { SecurityActionType, RuleBehavior } from '@sentinez/proto/sentinez/types/security/v1/rule';
import type {
  ChartQuery,
  ChartSeries as ApiSeries,
  QueryChartResponse,
} from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import {
  METHOD_COLORS,
  STATUS_COLORS,
  statusClassOf,
  type StatusClass,
} from '@/components/event-explorer/status';
import { CHART_COLORS, OTHER_COLOR, SERIES_COLORS, type ChartSeries } from '@/lib/chart';
import type { ChartLabels } from './use-chart-labels';

// DrawnSeries a series of a chart: its id is safe in the CSS, unlike the
// value it is of
export type DrawnSeries = ChartSeries & ApiSeries;

// The color of a value with a meaning of its own, none for the others
function meaningOf(field: string, key: string): string | undefined {
  if (field === 'status') return STATUS_COLORS[classOfKey(key)];
  if (field === 'method') return METHOD_COLORS[key.toUpperCase()];
  if (field === 'action') {
    switch (Number(key) as SecurityActionType) {
      case SecurityActionType.SECURITY_ACTION_TYPE_BLOCK:
        return STATUS_COLORS.s5xx;
      case SecurityActionType.SECURITY_ACTION_TYPE_CHALLENGE:
      case SecurityActionType.SECURITY_ACTION_TYPE_RATE_LIMIT:
        return STATUS_COLORS.s4xx;
      case SecurityActionType.SECURITY_ACTION_TYPE_SET_TAG:
        return STATUS_COLORS.s3xx;
      case SecurityActionType.SECURITY_ACTION_TYPE_LOG:
        return STATUS_COLORS.s2xx;
    }
  }
  if (field === 'behavior') {
    switch (Number(key) as RuleBehavior) {
      case RuleBehavior.RULE_BEHAVIOR_DENY:
        return STATUS_COLORS.s5xx;
      case RuleBehavior.RULE_BEHAVIOR_ALLOW:
        return STATUS_COLORS.s2xx;
      case RuleBehavior.RULE_BEHAVIOR_LOG:
        return STATUS_COLORS.s4xx;
    }
  }
  return undefined;
}

// The class a status key is of: a code, or a class of byStatusClass (2xx)
const classOfKey = (key: string): StatusClass =>
  key.endsWith('xx') ? (`s${key}` as StatusClass) : statusClassOf(Number(key));

/** The points of a and b added up, bucket by bucket, in the series a */
export const addSeries = (a: ApiSeries, b: ApiSeries): ApiSeries => ({
  ...a,
  points: a.points.map((p, i) => {
    const q = b.points[i];
    return q ? { ...p, value: p.value + q.value, empty: p.empty && q.empty } : p;
  }),
});

/** The values of a series added up over its buckets */
export const volumeOf = (s: ApiSeries) =>
  s.points.reduce((sum, p) => sum + (p.empty ? 0 : p.value), 0);

/**
 * data, a count by status, made a series per class (2xx, 3xx, 4xx, 5xx), the
 * lowest first: the values of its codes added up per bucket. The other
 * values, and the codes of no class, are the other series, last.
 */
export function byStatusClass(data: QueryChartResponse): QueryChartResponse {
  const classes = new Map<string, ApiSeries>();
  for (const s of data.series) {
    const cls = s.other ? 'other' : statusClassOf(Number(s.key));
    const key = cls === 'other' ? '' : cls.slice(1);
    const into = classes.get(key);
    classes.set(key, into ? addSeries(into, s) : { key, other: !key, points: s.points });
  }
  const series = [...classes.values()].sort(
    (a, b) => Number(a.other) - Number(b.other) || a.key.localeCompare(b.key),
  );
  return { ...data, series };
}

/**
 * The series of several queries split by the same field, those of a value
 * added up: the greatest first, past limit in the other one, last.
 */
export function addGroups(series: readonly ApiSeries[], limit: number): ApiSeries[] {
  const groups = new Map<string, ApiSeries>();
  let other: ApiSeries | undefined;
  const toOther = (s: ApiSeries) => {
    other = other ? addSeries(other, s) : { ...s, key: '', other: true };
  };
  for (const s of series) {
    const sum = groups.get(s.key);
    if (s.other) toOther(s);
    else groups.set(s.key, sum ? addSeries(sum, s) : s);
  }
  const ranked = [...groups.values()].sort((a, b) => volumeOf(b) - volumeOf(a));
  ranked.slice(limit).forEach(toOther);
  return [...ranked.slice(0, limit), ...(other ? [other] : [])];
}

// The colors, beside STATUS_COLORS, of the later values of one meaning
const EXTRA_COLORS = [SERIES_COLORS[4], SERIES_COLORS[6], SERIES_COLORS[2], SERIES_COLORS[1]];

// The color of each key: its meaning, for the first key of one, else a slot
// in the order of the keys, so that a change of rank repaints nothing
function colorsOf(field: string, keys: string[]): Map<string, string> {
  const colors = new Map<string, string>();
  const taken = new Set<string>();
  const palette: readonly string[] = keys.some((key) => meaningOf(field, key))
    ? EXTRA_COLORS
    : SERIES_COLORS;
  let slot = 0;
  for (const key of [...keys].sort()) {
    const meaning = meaningOf(field, key);
    const color = meaning && !taken.has(meaning) ? meaning : (palette[slot++] ?? OTHER_COLOR);
    taken.add(color);
    colors.set(key, color);
  }
  return colors;
}

/** The color of the line at an index of a chart of several lines (ChartLine) */
export const lineColorOf = (index: number): string => SERIES_COLORS[index] ?? OTHER_COLOR;

/**
 * The series of a response, labeled and colored, in its order. With names,
 * those of several lines (keyed by their index), one color each
 */
export function drawnSeries(
  query: ChartQuery,
  data: QueryChartResponse,
  labels: ChartLabels,
  otherLabel: string,
  names?: readonly string[],
): DrawnSeries[] {
  if (names) {
    return data.series.map((s, i) => ({
      ...s,
      id: `s${i}`,
      label: names[Number(s.key)] ?? labels.metric(query),
      color: lineColorOf(Number(s.key)),
    }));
  }
  const colors = colorsOf(
    query.groupBy,
    data.series.filter((s) => !s.other).map((s) => s.key),
  );
  return data.series.map((s, i) => ({
    ...s,
    id: `s${i}`,
    label: s.other
      ? otherLabel
      : query.groupBy
        ? labels.value(query.groupBy, s.key, query.kind)
        : labels.metric(query),
    color: s.other
      ? OTHER_COLOR
      : query.groupBy
        ? (colors.get(s.key) ?? OTHER_COLOR)
        : CHART_COLORS[1],
  }));
}

/**
 * The series in the order of their colors, the others last: drawn side by
 * side, neighbours have the colors checked to be told apart.
 */
export function inColorOrder(series: DrawnSeries[]): DrawnSeries[] {
  return [...series].sort((a, b) => {
    if (a.other !== b.other) return a.other ? 1 : -1;
    return a.key < b.key ? -1 : 1;
  });
}

// TimeRow the values of the series in the bucket starting at time (millis),
// null when there is none
export type TimeRow = { time: number; [series: string]: number | null };

export function timeRows(series: DrawnSeries[]): TimeRow[] {
  const first = series[0]?.points ?? [];
  return first.map((point, i) => {
    const row: TimeRow = { time: point.time?.getTime() ?? 0 };
    for (const s of series) {
      const p = s.points[i];
      row[s.id] = p && !p.empty ? p.value : null;
    }
    return row;
  });
}

/**
 * The rows of timeRows, each value made its share (%) of its bucket; null in
 * a bucket of none
 */
export function shareRows(series: DrawnSeries[]): TimeRow[] {
  return timeRows(series).map((row) => {
    const total = series.reduce((sum, s) => sum + (row[s.id] ?? 0), 0);
    const shared: TimeRow = { time: row.time };
    for (const s of series) {
      const value = row[s.id];
      shared[s.id] = total > 0 && value != null ? (value / total) * 100 : null;
    }
    return shared;
  });
}

/** The value of a series not over time, null when there is none */
export function soleValue(s: DrawnSeries): number | null {
  const p = s.points[0];
  return p && !p.empty ? p.value : null;
}

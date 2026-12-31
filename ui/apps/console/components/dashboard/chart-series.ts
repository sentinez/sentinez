import { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import type {
  ChartQuery,
  ChartSeries as ApiSeries,
  QueryChartResponse,
} from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import {
  BEHAVIOR_COLORS,
  CACHE_STATUS_COLORS,
  KEY_EXCHANGE_COLORS,
  METHOD_COLORS,
  OUTCOME_COLORS,
  RATE_LIMIT_ACTION_COLORS,
  SECRULE_ACTION_COLORS,
  STATUS_COLORS,
  TRAFFIC_ACTION_COLORS,
  keyExchangeOf,
  statusClassOf,
  type StatusClass,
} from '@/components/event-explorer/status';
import { CHART_COLORS, OTHER_COLOR, SERIES_COLORS, type ChartSeries } from '@/lib/chart';
import type { ChartLabels } from './use-chart-labels';

// DrawnSeries a series of a chart: its id is safe in the CSS, unlike the
// value it is of
export type DrawnSeries = ChartSeries & ApiSeries;

type Colors = Readonly<Record<string, string>>;

// The colors of the values with a meaning of their own, by field
const VALUE_COLORS: Readonly<Record<string, Colors>> = {
  action: Object.fromEntries([...SECRULE_ACTION_COLORS, ...RATE_LIMIT_ACTION_COLORS]),
  behavior: BEHAVIOR_COLORS,
  cache_status: Object.fromEntries(CACHE_STATUS_COLORS),
  outcome: Object.fromEntries(OUTCOME_COLORS),
  // of the series of byKeyExchange, not of a group
  tls_group: KEY_EXCHANGE_COLORS,
};
const TRAFFIC_ACTIONS: Colors = Object.fromEntries(TRAFFIC_ACTION_COLORS);

type MeaningOf = (key: string) => string | undefined;

// The color of a value of the group of a query with a meaning of its own, none
// for the others
function meaningsOf({ groupBy, kind }: ChartQuery): MeaningOf {
  if (groupBy === 'status') return (key) => STATUS_COLORS[classOfKey(key)];
  if (groupBy === 'method') return (key) => METHOD_COLORS[key.toUpperCase()];
  // numbered apart from the actions of the other rules
  const isTraffic = groupBy === 'action' && kind === EventKind.EVENT_KIND_TRAFFICRULE;
  const colors = isTraffic ? TRAFFIC_ACTIONS : VALUE_COLORS[groupBy];
  return (key) => colors?.[key];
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

// data with the series of the same key of keyOf added up per bucket, in the
// order of their keys, that of the empty key the other one, last
function foldSeries(data: QueryChartResponse, keyOf: (s: ApiSeries) => string): QueryChartResponse {
  const keyed = data.series.map((s) => {
    const key = keyOf(s);
    return { ...s, key, other: !key };
  });
  return { ...data, series: inColorOrder(addGroups(keyed, Infinity)) };
}

/**
 * data, a count by status, made a series per class (2xx, 3xx, 4xx, 5xx), the
 * lowest first: the values of its codes added up per bucket. The other
 * values, and the codes of no class, are the other series, last.
 */
export function byStatusClass(data: QueryChartResponse): QueryChartResponse {
  return foldSeries(data, (s) => {
    const cls = s.other ? 'other' : statusClassOf(Number(s.key));
    return cls === 'other' ? '' : cls.slice(1);
  });
}

/**
 * data, a count by TLS group, made a series per KeyExchange. The API counts
 * the requests without a group in the other series, so that one is unknown:
 * the query must keep every group (its limit).
 */
export function byKeyExchange(data: QueryChartResponse): QueryChartResponse {
  return foldSeries(data, (s) => keyExchangeOf(s.other ? '' : s.key));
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
function colorsOf(keys: string[], meaningOf: MeaningOf): Map<string, string> {
  const colors = new Map<string, string>();
  const taken = new Set<string>();
  const palette: readonly string[] = keys.some((key) => meaningOf(key))
    ? EXTRA_COLORS
    : SERIES_COLORS;
  let slot = 0;
  for (const key of [...keys].sort()) {
    const meaning = meaningOf(key);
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
    data.series.filter((s) => !s.other).map((s) => s.key),
    meaningsOf(query),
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
export function inColorOrder<S extends ApiSeries>(series: S[]): S[] {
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

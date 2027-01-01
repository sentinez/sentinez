import {
  ChartMetric,
  ChartUnit,
  QueryChartRequest,
  type ChartPoint,
  type ChartQuery,
  type ChartSource,
  type QueryChartResponse,
} from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import { HistogramInterval } from '@sentinez/proto/sentinez/types/v1/known';
import { DAY_MILLIS, QUANTILES, bucketMillisOf, intervalOf } from '@/lib/api/analytic/common';
import { sampleIngressRange, sampleRecordsOf } from '@/lib/faker/analytic/events';
import {
  matchesFilters,
  pushTo,
  sampleBuckets,
  valuesOf,
  type SampleRecord,
} from '@/lib/faker/analytic/records';

// ---- What the charts can ask, as the API answers it ----

const dimension = (name: string) => ({
  percentiles: false,
  name,
  array: [
    'matched_secrule_ids',
    'matched_rule_ids',
    'matched_trafficrule_ids',
    'severities',
  ].includes(name),
  unit: ChartUnit.CHART_UNIT_UNSPECIFIED,
});
const measure = (name: string, unit = ChartUnit.CHART_UNIT_UNSPECIFIED, percentiles = false) => ({
  name,
  array: false,
  unit,
  percentiles,
});
const RULE_REQUEST = ['request_ip', 'request_domain', 'request_path'];

const sourceOf = (
  kind: EventKind,
  names: string[],
  measures: ChartSource['measures'] = [],
): ChartSource => ({ kind, dimensions: names.map(dimension), measures });

export const SAMPLE_CHART_SOURCES: ChartSource[] = [
  sourceOf(
    EventKind.EVENT_KIND_HTTP_INGRESS,
    [
      'method',
      'status',
      'host',
      'client_ip',
      'country',
      'protocol',
      'path',
      'user_agent',
      'fingerprint',
      'response_content_type',
      'tls_group',
    ],
    [
      measure('duration_micros', ChartUnit.CHART_UNIT_MICROSECONDS, true),
      measure('request_bytes', ChartUnit.CHART_UNIT_BYTES),
      measure('response_bytes', ChartUnit.CHART_UNIT_BYTES),
    ],
  ),
  sourceOf(
    EventKind.EVENT_KIND_HTTP_EGRESS,
    ['upstream', 'status', 'method', 'path', 'content_type', 'protocol'],
    [
      measure('latency_micros', ChartUnit.CHART_UNIT_MICROSECONDS, true),
      measure('content_length', ChartUnit.CHART_UNIT_BYTES),
    ],
  ),
  sourceOf(EventKind.EVENT_KIND_SECRULE, ['matched_secrule_ids', 'action', ...RULE_REQUEST]),
  sourceOf(EventKind.EVENT_KIND_SECRATELIMIT, ['matched_secrule_ids', 'action', ...RULE_REQUEST]),
  sourceOf(
    EventKind.EVENT_KIND_SECRULESET,
    ['matched_rule_ids', 'severities', 'behavior', 'total_score', ...RULE_REQUEST],
    [measure('total_score')],
  ),
  sourceOf(EventKind.EVENT_KIND_TRAFFICRULE, [
    'matched_trafficrule_ids',
    'action',
    ...RULE_REQUEST,
  ]),
  sourceOf(EventKind.EVENT_KIND_CDNRULE, ['matched_cdnrule_id', 'cache_status', ...RULE_REQUEST]),
  sourceOf(EventKind.EVENT_KIND_WAITINGROOM, [
    'matched_waitingroom_id',
    'outcome',
    ...RULE_REQUEST,
  ]),
  sourceOf(
    EventKind.EVENT_KIND_BANDWIDTH,
    ['protocol'],
    [
      measure('bytes_in', ChartUnit.CHART_UNIT_BYTES),
      measure('bytes_out', ChartUnit.CHART_UNIT_BYTES),
      measure('packets_in'),
      measure('packets_out'),
    ],
  ),
];

// ---- The charts of the sample events, computed as the API does ----

// The metric of q over records, undefined for a metric of none
function metricOf(q: ChartQuery, records: SampleRecord[]): number | undefined {
  if (q.metric === ChartMetric.CHART_METRIC_COUNT) return records.length;
  if (q.metric === ChartMetric.CHART_METRIC_COUNT_DISTINCT) {
    return new Set(records.flatMap((r) => valuesOf(r, q.field))).size;
  }
  const numbers = records.map((r) => r.measures?.[q.field] ?? 0);
  const sum = numbers.reduce((total, n) => total + n, 0);
  if (q.metric === ChartMetric.CHART_METRIC_SUM) return sum;
  if (numbers.length === 0) return undefined;
  const quantile = QUANTILES[q.metric];
  if (quantile !== undefined) {
    const sorted = numbers.sort((a, b) => a - b);
    return sorted[Math.min(sorted.length - 1, Math.ceil(quantile * sorted.length) - 1)];
  }
  switch (q.metric) {
    case ChartMetric.CHART_METRIC_AVG:
      return sum / numbers.length;
    case ChartMetric.CHART_METRIC_MIN:
      return Math.min(...numbers);
    default:
      return Math.max(...numbers);
  }
}

const pointOf = (value: number | undefined, time?: Date): ChartPoint => ({
  time,
  value: value ?? 0,
  empty: value === undefined,
});

// The records of each series of q: those of the greatest values of its
// group, then the others, none for an array
function groupsOf(q: ChartQuery, records: SampleRecord[]) {
  if (!q.groupBy) return [{ key: '', other: false, records }];
  const groups = new Map<string, SampleRecord[]>();
  for (const r of records) {
    for (const key of valuesOf(r, q.groupBy)) {
      pushTo(groups, key, r);
    }
  }
  const top = [...groups.entries()]
    .map(([key, list]) => ({ key, other: false, records: list, rank: metricOf(q, list) ?? 0 }))
    .sort((a, b) => b.rank - a.rank)
    .slice(0, q.limit || 5);
  const kept = new Set(top.map((g) => g.key));
  const array = SAMPLE_CHART_SOURCES.find((s) => s.kind === q.kind)?.dimensions.find(
    (d) => d.name === q.groupBy,
  )?.array;
  const rest = array ? [] : records.filter((r) => !valuesOf(r, q.groupBy).some((v) => kept.has(v)));
  return rest.length ? [...top, { key: '', other: true, records: rest }] : top;
}

// The records of the last range of each kind: the panels of a page ask for
// the same one, and making them is most of the work of a chart
const _lastRecords = new Map<EventKind, { key: string; records: SampleRecord[] }>();

function cachedRecordsOf(kind: EventKind, resourceIds: string[], from: Date, to: Date) {
  const key = `${resourceIds.join(',')}|${from.getTime()}|${to.getTime()}`;
  const last = _lastRecords.get(kind);
  if (last?.key === key) return last.records;
  const records = sampleRecordsOf(kind, sampleIngressRange({ resourceIds, from, to }));
  _lastRecords.set(kind, { key, records });
  return records;
}

export function sampleChart(partial: Partial<QueryChartRequest>): QueryChartResponse {
  const req = QueryChartRequest.fromPartial(partial as QueryChartRequest);
  const q = req.query;
  if (!q) throw new Error('query is required');
  const to = req.to ?? new Date();
  const interval = req.interval || undefined;
  const millis = bucketMillisOf(req.resolution, interval);
  const buckets = req.timeSeries ? sampleBuckets(req.resolution, req.to, req.from, interval) : [];
  const from = req.from ?? buckets[0] ?? new Date(to.getTime() - DAY_MILLIS);
  const records = cachedRecordsOf(q.kind, req.resourceIds, from, to).filter((r) =>
    matchesFilters(r, q.filters),
  );

  const series = groupsOf(q, records).map((group) => {
    const byBucket = new Map<number, SampleRecord[]>();
    for (const r of group.records) {
      pushTo(byBucket, Math.floor(r.time / millis) * millis, r);
    }
    return {
      key: group.key,
      other: group.other,
      points: req.timeSeries
        ? buckets.map((time) => pointOf(metricOf(q, byBucket.get(time.getTime()) ?? []), time))
        : [pointOf(metricOf(q, group.records))],
    };
  });
  const unit =
    SAMPLE_CHART_SOURCES.find((s) => s.kind === q.kind)?.measures.find((m) => m.name === q.field)
      ?.unit ?? ChartUnit.CHART_UNIT_UNSPECIFIED;

  return {
    series,
    unit,
    interval: req.timeSeries
      ? req.interval || intervalOf(req.resolution)
      : HistogramInterval.HISTOGRAM_INTERVAL_UNSPECIFIED,
    from,
    to,
    truncated: false,
  };
}

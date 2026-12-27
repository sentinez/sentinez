import type {
  FieldTopValues,
  HistogramPoint,
} from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import type {
  HistogramInterval,
  HistogramResolution,
} from '@sentinez/proto/sentinez/types/v1/known';
import { parseFilter, type FilterOp } from '@/components/event-explorer/types';
import { MAX_BUCKETS, bucketMillisOf, spanOf } from '@/lib/api/analytic/common';

// The sample buckets of a resolution, or of the narrower interval: those
// ending with the one of `to`, else the current one, and starting with the
// one of `from` (the latest MAX_BUCKETS of them), else over the span of the
// resolution
export function sampleBuckets(
  resolution: HistogramResolution,
  to?: Date,
  from?: Date,
  interval?: HistogramInterval,
): Date[] {
  const millis = bucketMillisOf(resolution, interval);
  const spanned = spanOf(resolution) / millis;
  const end = Math.ceil((to ?? new Date(Date.now() + 1)).getTime() / millis);
  const count = from
    ? Math.min(Math.max(end - Math.floor(from.getTime() / millis), 0), MAX_BUCKETS)
    : spanned;
  return Array.from({ length: count }, (_, i) => new Date((end - count + i) * millis));
}

// Sample client ips: the first ones visit every hour, the others now and then
export const SAMPLE_IPS = [
  '203.0.113.7',
  '198.51.100.23',
  '192.0.2.41',
  '203.0.113.88',
  '198.51.100.5',
];

// ---- Sample records, counted the way the API counts them ----

// SampleRecord a sample event as the histogram and the top values count it
export type SampleRecord = {
  time: number;
  resourceId: string;
  key: number;
  fields: Record<string, string | string[]>;
  /** The numbers a chart aggregates */
  measures?: Record<string, number>;
};

// The values of a field of a sample record, the empty ones left out
export const valuesOf = (r: SampleRecord, field: string): string[] => {
  const raw = r.fields[field] ?? '';
  return [...new Set(Array.isArray(raw) ? raw : [raw])].filter(Boolean);
};

// Adds item to the list of key
export function pushTo<K, V>(lists: Map<K, V[]>, key: K, item: V) {
  const list = lists.get(key);
  if (list) list.push(item);
  else lists.set(key, [item]);
}

// Whether a sample event is of one of the requests, as the API filters
// request_ids: every one when empty
export const ofRequests =
  <T>(requestIds: string[], requestOf: (e: T) => string) =>
  (e: T) =>
    requestIds.length === 0 || requestIds.includes(requestOf(e));

// The number of an IPv4, NaN of another text
const ipv4Of = (ip: string) =>
  /^\d+(\.\d+){3}$/.test(ip) ? ip.split('.').reduce((n, octet) => n * 256 + Number(octet), 0) : NaN;

// Whether ip is of the CIDR, or is the IP, network; the samples are IPv4
function inNetwork(ip: string, network: string): boolean {
  const [base = '', bits = '32'] = network.split('/');
  const size = 2 ** (32 - Number(bits));
  return Math.floor(ipv4Of(ip) / size) === Math.floor(ipv4Of(base) / size);
}

// How the operators of the API compare a value got to the wanted one
const COMPARE: Record<Exclude<FilterOp, 'ne'>, (got: string, want: string) => boolean> = {
  eq: (got, want) => got === want,
  contains: (got, want) => got.toLowerCase().includes(want.toLowerCase()),
  prefix: (got, want) => got.toLowerCase().startsWith(want.toLowerCase()),
  gte: (got, want) => Number(got) >= Number(want),
  lte: (got, want) => Number(got) <= Number(want),
  cidr: inNetwork,
};

// Whether a sample record matches all the field filters, as the API filters
// them: by an element of a repeated field, none of them for `ne`
export const matchesFilters = (r: SampleRecord, filters: string[]) =>
  filters.map(parseFilter).every(({ field, op = 'eq', value: want }) => {
    const got = [r.fields[field] ?? []].flat();
    return op === 'ne' ? !got.includes(want) : got.some((v) => COMPARE[op](v, want));
  });

const pointId = (time: number, resourceId: string, key: number) => `${time}|${resourceId}|${key}`;

// The points of the histogram of the records in buckets of millis, one per
// bucket, resource and key; as the API, one of total 0 at least per bucket and
// resource of resourceIds
export function countPoints(
  buckets: Date[],
  resourceIds: string[],
  records: SampleRecord[],
  millis: number,
): HistogramPoint[] {
  const points = new Map<string, HistogramPoint>();
  for (const time of buckets) {
    for (const resourceId of resourceIds) {
      points.set(pointId(time.getTime(), resourceId, 0), { time, resourceId, key: 0, total: 0 });
    }
  }
  for (const r of records) {
    const start = Math.floor(r.time / millis) * millis;
    const id = pointId(start, r.resourceId, r.key);
    const point = points.get(id) ?? {
      time: new Date(start),
      resourceId: r.resourceId,
      key: r.key,
      total: 0,
    };
    point.total++;
    points.set(id, point);
  }
  return [...points.values()];
}

// The top values of the fields of the records (all of them when none),
// the empty values left out, a record once per element, at most limit
// (5 by default, up to 20) per field
export function countTopValues(
  records: SampleRecord[],
  fields: string[],
  limit: number,
): { total: number; fields: FieldTopValues[] } {
  const max = Math.min(limit > 0 ? limit : 5, 20);
  const names = fields.length ? fields : Object.keys(records[0]?.fields ?? {});
  return {
    total: records.length,
    fields: names.map((field) => {
      const counts = new Map<string, number>();
      for (const r of records) {
        for (const value of valuesOf(r, field)) {
          counts.set(value, (counts.get(value) ?? 0) + 1);
        }
      }
      const values = [...counts.entries()]
        .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))
        .slice(0, max)
        .map(([value, total]) => ({ value, total, share: total / records.length }));
      return { field, values };
    }),
  };
}

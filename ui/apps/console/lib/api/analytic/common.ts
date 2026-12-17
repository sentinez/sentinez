import { ChartMetric } from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import { HistogramInterval, HistogramResolution } from '@sentinez/proto/sentinez/types/v1/known';
import axios from 'axios';

import { API_BASE_PATH } from '@/lib/api/base';
import type { ApiOptions } from '@/lib/api/options';
import { fallbackOf } from '@/lib/api/fallback';
import { toQuery } from '@/lib/api/pages';

export type { ApiOptions };

// The quantile of each percentile metric: the ones that are not here are not percentiles
export const QUANTILES: Partial<Record<ChartMetric, number>> = {
  [ChartMetric.CHART_METRIC_P50]: 0.5,
  [ChartMetric.CHART_METRIC_P90]: 0.9,
  [ChartMetric.CHART_METRIC_P95]: 0.95,
  [ChartMetric.CHART_METRIC_P99]: 0.99,
};

export const withFallback = fallbackOf('analytic');

// The codecs of a request and of its response, generated from the proto
type Codecs<Req, Resp> = {
  req: { toJSON(message: Req): unknown };
  resp: { fromJSON(object: unknown): Resp };
};

// GET path with the query params of req, else the sample response; the
// repeated fields repeat their key (collectionFormat: multi)
export async function getJSON<Req, Resp>(
  path: string,
  req: Req,
  codecs: Codecs<Req, Resp>,
  sample: () => Resp,
  options?: ApiOptions,
): Promise<Resp> {
  return withFallback<Resp>(
    path,
    sample,
  )(async () => {
    const resp = await axios.get(`${API_BASE_PATH}${path}`, {
      params: toQuery(codecs.req.toJSON(req)),
      paramsSerializer: { indexes: null },
      signal: options?.signal,
    });
    return codecs.resp.fromJSON(resp.data ?? {});
  });
}

export const SECOND_MILLIS = 1000;
export const MINUTE_MILLIS = 60 * SECOND_MILLIS;
export const HOUR_MILLIS = 60 * MINUTE_MILLIS;
export const DAY_MILLIS = 24 * HOUR_MILLIS;

// BucketUnit the unit a duration is told in
type BucketUnit = 'second' | 'minute' | 'hour' | 'day';

// The width of the buckets of each interval (histogram _bucket)
const INTERVAL_MILLIS: Record<HistogramInterval, number> = {
  [HistogramInterval.HISTOGRAM_INTERVAL_UNSPECIFIED]: MINUTE_MILLIS,
  [HistogramInterval.HISTOGRAM_INTERVAL_10_SECONDS]: 10 * SECOND_MILLIS,
  [HistogramInterval.HISTOGRAM_INTERVAL_30_SECONDS]: 30 * SECOND_MILLIS,
  [HistogramInterval.HISTOGRAM_INTERVAL_1_MINUTE]: MINUTE_MILLIS,
  [HistogramInterval.HISTOGRAM_INTERVAL_5_MINUTES]: 5 * MINUTE_MILLIS,
  [HistogramInterval.HISTOGRAM_INTERVAL_10_MINUTES]: 10 * MINUTE_MILLIS,
  [HistogramInterval.HISTOGRAM_INTERVAL_15_MINUTES]: 15 * MINUTE_MILLIS,
  [HistogramInterval.HISTOGRAM_INTERVAL_30_MINUTES]: 30 * MINUTE_MILLIS,
  [HistogramInterval.HISTOGRAM_INTERVAL_1_HOUR]: HOUR_MILLIS,
  [HistogramInterval.HISTOGRAM_INTERVAL_3_HOURS]: 3 * HOUR_MILLIS,
  [HistogramInterval.HISTOGRAM_INTERVAL_12_HOURS]: 12 * HOUR_MILLIS,
  [HistogramInterval.UNRECOGNIZED]: MINUTE_MILLIS,
};

const UNIT_MILLIS: [BucketUnit, number][] = [
  ['day', DAY_MILLIS],
  ['hour', HOUR_MILLIS],
  ['minute', MINUTE_MILLIS],
  ['second', SECOND_MILLIS],
];

// A duration (millis) in the largest unit it is a whole number of, e.g.
// 30 days, 12 hours
export function durationOf(millis: number): { count: number; unit: BucketUnit } {
  const [unit, size] = UNIT_MILLIS.find(([, size]) => millis % size === 0) ?? ['second', 1000];
  return { count: millis / size, unit };
}

// The most buckets the API returns, the latest ones (histogram MaxBuckets)
export const MAX_BUCKETS = 1000;

// The range each resolution charts and the interval of its buckets, as
// the API has them (histogram _span, _resolutions); unspecified: the API
// picks one hour without a range
const RESOLUTION_SPECS: Record<HistogramResolution, { span: number; interval: HistogramInterval }> =
  {
    [HistogramResolution.HISTOGRAM_RESOLUTION_UNSPECIFIED]: {
      span: HOUR_MILLIS,
      interval: HistogramInterval.HISTOGRAM_INTERVAL_1_MINUTE,
    },
    [HistogramResolution.HISTOGRAM_RESOLUTION_5_MINUTES]: {
      span: 5 * MINUTE_MILLIS,
      interval: HistogramInterval.HISTOGRAM_INTERVAL_10_SECONDS,
    },
    [HistogramResolution.HISTOGRAM_RESOLUTION_15_MINUTES]: {
      span: 15 * MINUTE_MILLIS,
      interval: HistogramInterval.HISTOGRAM_INTERVAL_30_SECONDS,
    },
    [HistogramResolution.HISTOGRAM_RESOLUTION_30_MINUTES]: {
      span: 30 * MINUTE_MILLIS,
      interval: HistogramInterval.HISTOGRAM_INTERVAL_1_MINUTE,
    },
    [HistogramResolution.HISTOGRAM_RESOLUTION_1_HOUR]: {
      span: HOUR_MILLIS,
      interval: HistogramInterval.HISTOGRAM_INTERVAL_1_MINUTE,
    },
    [HistogramResolution.HISTOGRAM_RESOLUTION_3_HOURS]: {
      span: 3 * HOUR_MILLIS,
      interval: HistogramInterval.HISTOGRAM_INTERVAL_5_MINUTES,
    },
    [HistogramResolution.HISTOGRAM_RESOLUTION_6_HOURS]: {
      span: 6 * HOUR_MILLIS,
      interval: HistogramInterval.HISTOGRAM_INTERVAL_10_MINUTES,
    },
    [HistogramResolution.HISTOGRAM_RESOLUTION_12_HOURS]: {
      span: 12 * HOUR_MILLIS,
      interval: HistogramInterval.HISTOGRAM_INTERVAL_15_MINUTES,
    },
    [HistogramResolution.HISTOGRAM_RESOLUTION_24_HOURS]: {
      span: DAY_MILLIS,
      interval: HistogramInterval.HISTOGRAM_INTERVAL_30_MINUTES,
    },
    [HistogramResolution.HISTOGRAM_RESOLUTION_2_DAYS]: {
      span: 2 * DAY_MILLIS,
      interval: HistogramInterval.HISTOGRAM_INTERVAL_1_HOUR,
    },
    [HistogramResolution.HISTOGRAM_RESOLUTION_7_DAYS]: {
      span: 7 * DAY_MILLIS,
      interval: HistogramInterval.HISTOGRAM_INTERVAL_3_HOURS,
    },
    [HistogramResolution.HISTOGRAM_RESOLUTION_30_DAYS]: {
      span: 30 * DAY_MILLIS,
      interval: HistogramInterval.HISTOGRAM_INTERVAL_12_HOURS,
    },
    [HistogramResolution.UNRECOGNIZED]: {
      span: HOUR_MILLIS,
      interval: HistogramInterval.HISTOGRAM_INTERVAL_1_MINUTE,
    },
  };

// The width and number of the buckets of each resolution, as the API
// returns them: its span over the width of its interval
export const RESOLUTION_BUCKETS = Object.fromEntries(
  Object.entries(RESOLUTION_SPECS).map(([resolution, { span, interval }]) => {
    const millis = INTERVAL_MILLIS[interval];
    return [resolution, { millis, count: span / millis }];
  }),
) as Record<HistogramResolution, { millis: number; count: number }>;

// The time the buckets of a resolution cover
export const spanOf = (resolution: HistogramResolution) => RESOLUTION_SPECS[resolution].span;

// The interval of the buckets of a resolution
export const intervalOf = (resolution: HistogramResolution) =>
  RESOLUTION_SPECS[resolution].interval;

// The resolution of the visitors of a resource: the last 24 hours
export const VISITORS_RESOLUTION = HistogramResolution.HISTOGRAM_RESOLUTION_24_HOURS;

// The resolutions of a histogram, the shortest first (histogram
// _ascending): those of RESOLUTION_SPECS, but unspecified and unrecognized
export const RESOLUTIONS = (Object.keys(RESOLUTION_SPECS).map(Number) as HistogramResolution[])
  .filter((r) => r > HistogramResolution.HISTOGRAM_RESOLUTION_UNSPECIFIED)
  .sort((a, b) => spanOf(a) - spanOf(b));

// The longest resolution, that of a range longer than every one
const LONGEST_RESOLUTION = RESOLUTIONS[RESOLUTIONS.length - 1]!;

// How long the events, and their histograms, are kept: the API refuses a
// range starting before (schema.EventRetention)
export const EVENT_RETENTION_MILLIS = 30 * DAY_MILLIS;

// The buckets of seconds are kept a week (histogram _secondRetention)
const SECOND_RETENTION_MILLIS = 7 * DAY_MILLIS;

/**
 * Whether a resolution charts a range of span (millis) starting age ago,
 * as the API decides it (histogram resolutionSpec.fits): its buckets are
 * still kept then, and its span holds the range but one bucket.
 */
export function fits(resolution: HistogramResolution, span: number, age = 0): boolean {
  const { millis } = RESOLUTION_BUCKETS[resolution];
  if (millis < MINUTE_MILLIS && age > SECOND_RETENTION_MILLIS) return false;
  return spanOf(resolution) + millis >= span;
}

// The shortest resolution fitting a range of span (millis) starting age
// ago, the longest beyond them all
export function resolutionOfSpan(span: number, age = 0): HistogramResolution {
  return RESOLUTIONS.find((r) => fits(r, span, age)) ?? LONGEST_RESOLUTION;
}

// The width of the buckets of a histogram: the interval the API answered
// with, else the one of its resolution
export function bucketMillisOf(
  resolution: HistogramResolution,
  interval?: HistogramInterval,
): number {
  return interval ? INTERVAL_MILLIS[interval] : RESOLUTION_BUCKETS[resolution].millis;
}

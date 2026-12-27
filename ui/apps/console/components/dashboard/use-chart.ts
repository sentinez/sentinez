'use client';

import { useEffect, useRef, useState } from 'react';
import axios from 'axios';

import type {
  ChartQuery,
  QueryChartResponse,
} from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import type {
  HistogramInterval,
  HistogramResolution,
} from '@sentinez/proto/sentinez/types/v1/known';
import { queryChart } from '@/lib/api/analytic';
import { mapLimited } from '@/lib/concurrency';
import { withMinLoading } from '@/lib/delays';
import { addGroups, addSeries, volumeOf } from './chart-series';

// ChartRange the time range of the charts of a page; its key changes when
// they are loaded again
export type ChartRange = {
  from: number;
  to?: number;
  resolution: HistogramResolution;
  /** Buckets narrower than those of the resolution; theirs when unset */
  interval?: HistogramInterval;
  key: number;
};

// ChartFailure why a chart could not be loaded
export type ChartFailure = 'chartFailed' | 'chartTimeout' | 'chartForbidden';

function failureOf(err: unknown): ChartFailure {
  const status = axios.isAxiosError(err) ? err.response?.status : undefined;
  if (status === 504) return 'chartTimeout';
  if (status === 403) return 'chartForbidden';
  return 'chartFailed';
}

// LoadedChart a chart and what it is of
type LoadedChart = {
  query: ChartQuery;
  timeSeries: boolean;
  resolution: HistogramResolution;
  resp: QueryChartResponse;
  /** Whether it is that of the fallback */
  fellBack: boolean;
};

const EMPTY: QueryChartResponse = {
  series: [],
  unit: 0,
  interval: 0,
  truncated: false,
};

// The groups of a query without a limit, as the API has it
const DEFAULT_LIMIT = 5;

// The queries of a chart running at once: the API computes few charts at a
// time, and those waiting for their turn may time out
const MAX_RUNNING = 4;

/** A line of a chart: its queries, the values of them all added up */
export type ChartLine = { name: string; queries: readonly ChartQuery[] };

/**
 * The answers to the queries of each line, one response, the unit and buckets
 * those of the first: a series per line, keyed by its index, or, of queries
 * split by a field, a series per value (addGroups)
 */
function merged(lines: QueryChartResponse[][], query: ChartQuery): QueryChartResponse {
  const resps = lines.flat();
  const [first] = resps;
  if (!first || (query.groupBy && resps.length === 1)) return first ?? EMPTY;
  return {
    ...first,
    series: query.groupBy
      ? addGroups(
          resps.flatMap((r) => r.series),
          query.limit || DEFAULT_LIMIT,
        )
      : lines.flatMap((line, i) => {
          const [head, ...rest] = line.flatMap((r) => r.series);
          return head ? [{ ...rest.reduce(addSeries, head), key: String(i) }] : [];
        }),
    truncated: resps.some((r) => r.truncated),
  };
}

const isEmpty = (resps: QueryChartResponse[][]) =>
  resps.flat().every((r) => r.series.every((s) => volumeOf(s) === 0));

/**
 * The chart of a query over a range, over time or not, its failure kept: a dashboard shows it
 * in the panel, not as a toast. Nothing is loaded while `enabled` is false;
 * the chart before stays while the next one loads, unless it is of the other
 * shape (over time or not). Several lines, of a query or more each, are drawn
 * together (merged).
 * The events are those of a resource, or of several together.
 * The lines of a fallback are drawn instead when the first ones have only
 * zeros, unless theirs do too.
 */
export function useChart(
  lines: readonly (readonly ChartQuery[])[],
  timeSeries: boolean,
  resourceId: string | readonly string[],
  range: ChartRange,
  enabled: boolean,
  fallback?: readonly (readonly ChartQuery[])[],
) {
  const [data, setData] = useState<LoadedChart | null>(null);
  const [failure, setFailure] = useState<ChartFailure | null>(null);
  const [loading, setLoading] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const queryKey = JSON.stringify(lines);
  const fallbackKey = JSON.stringify(fallback ?? []);
  const resourceKey = [resourceId].flat().join();
  const { from, to, resolution, interval, key } = range;
  const shown = data?.timeSeries === timeSeries ? data : null;
  // Synced before the effect that loads
  const kept = useRef(false);
  useEffect(() => {
    kept.current = shown !== null;
  });

  useEffect(() => {
    if (!enabled || !resourceKey || !queryKey) return;
    const controller = new AbortController();
    const asked = JSON.parse(queryKey) as ChartQuery[][];
    const instead = JSON.parse(fallbackKey) as ChartQuery[][];
    const shownQuery = asked[0]?.[0];
    if (!shownQuery) return;
    setLoading(true);
    setFailure(null);
    const window = {
      timeSeries,
      resourceIds: resourceKey.split(','),
      from: new Date(from),
      to: to === undefined ? undefined : new Date(to),
      resolution,
      interval,
    };
    const answersTo = async (lines: ChartQuery[][]) => {
      const resps = await mapLimited(lines.flat(), MAX_RUNNING, (query) =>
        queryChart({ ...window, query }, { signal: controller.signal }),
      );
      let end = 0;
      return lines.map((line) => resps.slice(end, (end += line.length)));
    };
    const load = async () => {
      const answers = await answersTo(asked);
      const insteadQuery = instead[0]?.[0];
      if (insteadQuery && isEmpty(answers)) {
        const others = await answersTo(instead);
        if (!isEmpty(others)) {
          return { query: insteadQuery, resp: merged(others, insteadQuery), fellBack: true };
        }
      }
      return { query: shownQuery, resp: merged(answers, shownQuery), fellBack: false };
    };
    const request = load();
    // Without a chart to keep, the placeholder stands in, not for an instant
    (kept.current ? request : withMinLoading(request))
      .then((loaded) => {
        if (controller.signal.aborted) return;
        setData({ ...loaded, timeSeries, resolution });
      })
      .catch((err: unknown) => {
        if (axios.isCancel(err) || controller.signal.aborted) return;
        setData(null);
        setFailure(failureOf(err));
        setLoading(false);
        // the queries left would be for nothing
        controller.abort();
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [
    queryKey,
    fallbackKey,
    timeSeries,
    resourceKey,
    from,
    to,
    resolution,
    interval,
    key,
    attempt,
    enabled,
  ]);

  return { data: shown, failure, loading, retry: () => setAttempt((n) => n + 1) };
}

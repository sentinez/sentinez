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
import { withMinLoading } from '@/lib/delays';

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
};

const EMPTY: QueryChartResponse = {
  series: [],
  unit: 0,
  interval: 0,
  truncated: false,
};

/**
 * The series of several queries side by side, one response: each series
 * keyed by the index of its query, the unit and buckets those of the first
 */
function merged(resps: QueryChartResponse[]): QueryChartResponse {
  const [first] = resps;
  if (!first || resps.length === 1) return first ?? EMPTY;
  return {
    ...first,
    series: resps.flatMap((r, i) => r.series.map((s) => ({ ...s, key: String(i) }))),
    truncated: resps.some((r) => r.truncated),
  };
}

/**
 * The chart of a query over a range, over time or not, its failure kept: a dashboard shows it
 * in the panel, not as a toast. Nothing is loaded while `enabled` is false;
 * the chart before stays while the next one loads, unless it is of the other
 * shape (over time or not). Several queries are drawn together (merged).
 */
export function useChart(
  queries: readonly ChartQuery[],
  timeSeries: boolean,
  resourceId: string,
  range: ChartRange,
  enabled: boolean,
) {
  const [data, setData] = useState<LoadedChart | null>(null);
  const [failure, setFailure] = useState<ChartFailure | null>(null);
  const [loading, setLoading] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const queryKey = JSON.stringify(queries);
  const { from, to, resolution, interval, key } = range;
  const shown = data?.timeSeries === timeSeries ? data : null;
  // Synced before the effect that loads
  const kept = useRef(false);
  useEffect(() => {
    kept.current = shown !== null;
  });

  useEffect(() => {
    if (!enabled || !resourceId || !queryKey) return;
    const controller = new AbortController();
    const asked = JSON.parse(queryKey) as ChartQuery[];
    const [shownQuery] = asked;
    if (!shownQuery) return;
    setLoading(true);
    setFailure(null);
    const window = {
      timeSeries,
      resourceIds: [resourceId],
      from: new Date(from),
      to: to === undefined ? undefined : new Date(to),
      resolution,
      interval,
    };
    const request = Promise.all(
      asked.map((query) => queryChart({ ...window, query }, { signal: controller.signal })),
    ).then(merged);
    // Without a chart to keep, the placeholder stands in, not for an instant
    (kept.current ? request : withMinLoading(request))
      .then((resp) => {
        if (controller.signal.aborted) return;
        setData({ query: shownQuery, timeSeries, resolution, resp });
      })
      .catch((err: unknown) => {
        if (axios.isCancel(err) || controller.signal.aborted) return;
        setData(null);
        setFailure(failureOf(err));
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [queryKey, timeSeries, resourceId, from, to, resolution, interval, key, attempt, enabled]);

  return { data: shown, failure, loading, retry: () => setAttempt((n) => n + 1) };
}

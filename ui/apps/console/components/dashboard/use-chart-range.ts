'use client';

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';

import { chartIntervalOf, resolutionOf, windowOf, zoomOf, type TimeRange } from '@/lib/time-range';
import type { ChartRange } from './use-chart';

/**
 * The time range of the charts of a page, the last 24 hours at first: the one of
 * its picker, and the one its charts load, in narrow buckets to show the
 * peaks. `zoom` goes into the range of a drag over a chart, `refresh` loads
 * the charts again.
 */
export function useChartRange() {
  const [range, setRange] = useState<TimeRange>({ quick: 'last24h' });
  // When the range was picked or refreshed: a quick range ends then
  const [now, setNow] = useState(() => Date.now());

  const chartRange = useMemo<ChartRange>(() => {
    const resolution = resolutionOf(range, now);
    const interval = chartIntervalOf(resolution);
    return { ...windowOf(range, now), resolution, interval, key: now };
  }, [range, now]);
  const pickRange = useCallback((next: TimeRange) => {
    setRange(next);
    setNow(Date.now());
  }, []);
  // stable, whatever the range: every chart is drawn again, and animated, for
  // another one
  const shownRange = useRef(chartRange);
  useEffect(() => {
    shownRange.current = chartRange;
  }, [chartRange]);
  const zoom = useCallback(
    (from: number, to: number) => {
      const { resolution, ...loaded } = shownRange.current;
      pickRange(zoomOf(resolution, from, to, loaded));
    },
    [pickRange],
  );
  const refresh = useCallback(() => setNow(Date.now()), []);

  return { range, chartRange, pickRange, zoom, refresh };
}

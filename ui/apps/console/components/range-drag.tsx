'use client';

import { useEffect, useMemo, useRef, useState, useSyncExternalStore, type MouseEvent } from 'react';
import { useFormatter } from 'next-intl';
import {
  DefaultZIndexes,
  ZIndexLayer,
  getRelativeCoordinate,
  usePlotArea,
  type MouseHandlerDataParam,
  type PlotArea,
} from 'recharts';

import { SECOND_MILLIS } from '@/lib/api/analytic';
import { SECONDS_TICK } from '@/lib/time-range';

type ChartEvent = MouseEvent<SVGGraphicsElement>;

// Drag the pointer positions a drag went from and to (px from the chart
// left), and the bucket it started on, the one a click selects
type Drag = { startX: number; endX: number; bucket?: number };

// A drag shorter than this (px) is a click
const CLICK_PX = 4;

// The x of a chart mouse event from the chart left (px)
const xOf = (event: ChartEvent) => getRelativeCoordinate(event).relativeX;

/** Buckets the buckets of a chart, as its time axis lays them out */
interface Buckets {
  /** Oldest first, every one of them present */
  data: readonly { time: number }[];
  /** The width of a bucket, in millis */
  bucketMillis: number;
  /**
   * The buckets share the width of the plot evenly (the band axis of bars),
   * else the first one starts at its left and the last one at its right (the
   * point axis of lines and areas)
   */
  band: boolean;
}

interface Options extends Buckets {
  /** A click: the start of the bucket under it */
  onSelect?: (time: number) => void;
  /** A drag: the range it went over, to the second; off without */
  onSelectRange?: (from: number, to: number) => void;
}

// DragStore the drag of a chart, out of the state of its owner: only the
// layer renders as it moves
class DragStore {
  drag: Drag | null = null;
  plot: PlotArea | undefined;
  private listener: (() => void) | null = null;

  set = (drag: Drag | null) => {
    this.drag = drag;
    this.listener?.();
  };

  get = () => this.drag;

  subscribe = (listener: () => void) => {
    this.listener = listener;
    return () => {
      this.listener = null;
    };
  };
}

// The time at an x of the plot, to the second
function timeAt(x: number, plot: PlotArea, { data, bucketMillis, band }: Buckets): number {
  const first = data[0]?.time ?? 0;
  const ratio = (x - plot.x) / plot.width;
  // The right of a point axis is the start of the last bucket: a drag up to
  // it takes the whole of that bucket
  if (ratio >= 1) return first + data.length * bucketMillis;
  const shown = band || data.length === 1 ? data.length : data.length - 1;
  return Math.round((first + ratio * shown * bucketMillis) / SECOND_MILLIS) * SECOND_MILLIS;
}

// What a drag went over, in the plot (px) and in time; undefined for a click
function draggedOf(drag: Drag | null, plot: PlotArea | undefined, buckets: Buckets) {
  if (!drag || !plot || plot.width <= 0 || buckets.data.length === 0) return undefined;
  const clamp = (x: number) => Math.min(Math.max(x, plot.x), plot.x + plot.width);
  const left = clamp(Math.min(drag.startX, drag.endX));
  const right = clamp(Math.max(drag.startX, drag.endX));
  if (right - left < CLICK_PX) return undefined;
  const from = timeAt(left, plot, buckets);
  const to = Math.max(timeAt(right, plot, buckets), from + SECOND_MILLIS);
  return { left, right, from, to };
}

/**
 * Picks a time range by a drag over a chart over time, however wide its
 * buckets: the props of the chart, and the layer it draws last. The caller
 * does not render as the drag moves.
 */
export function useRangeDrag(options: Options) {
  const [store] = useState(() => new DragStore());
  const latest = useRef(options);
  useEffect(() => {
    latest.current = options;
  });

  const props = useMemo(
    () => ({
      onMouseDown: (state: MouseHandlerDataParam, event: ChartEvent) => {
        const x = xOf(event);
        const bucket = latest.current.data[Number(state?.activeTooltipIndex)]?.time;
        store.set({ startX: x, endX: x, bucket });
      },
      onMouseMove: (_: MouseHandlerDataParam, event: ChartEvent) => {
        if (store.drag) store.set({ ...store.drag, endX: xOf(event) });
      },
      onMouseUp: () => {
        const { onSelect, onSelectRange } = latest.current;
        const { drag } = store;
        const dragged = draggedOf(drag, store.plot, latest.current);
        store.set(null);
        if (dragged) onSelectRange?.(dragged.from, dragged.to);
        else if (drag?.bucket !== undefined) onSelect?.(drag.bucket);
      },
      onMouseLeave: () => store.set(null),
    }),
    [store],
  );

  if (!options.onSelectRange) return { props: undefined, layer: null };
  const { data, bucketMillis, band } = options;
  return { props, layer: <DragLayer store={store} buckets={{ data, bucketMillis, band }} /> };
}

/**
 * The layer of a drag in the chart: reports its plot area to the store, and
 * shades what is dragged over, labeled with its times. Both are drawn over
 * the series, the label over everything else too.
 */
function DragLayer({ store, buckets }: { store: DragStore; buckets: Buckets }) {
  const format = useFormatter();
  const plot = usePlotArea();
  useEffect(() => {
    store.plot = plot;
  }, [plot, store]);
  const drag = useSyncExternalStore(store.subscribe, store.get, store.get);
  const dragged = draggedOf(drag, plot, buckets);
  if (!plot || !dragged) return null;
  const { left, right } = dragged;
  const secondOf = (time: number) => format.dateTime(new Date(time), SECONDS_TICK);
  return (
    <>
      <ZIndexLayer zIndex={DefaultZIndexes.activeBar + 1}>
        <rect
          x={left}
          y={plot.y}
          width={right - left}
          height={plot.height}
          className="pointer-events-none fill-primary/15 stroke-primary/40"
        />
      </ZIndexLayer>
      <ZIndexLayer zIndex={DefaultZIndexes.label + 1}>
        <foreignObject
          x={(left + right) / 2 - 80}
          y={plot.y}
          width={160}
          height={24}
          className="range-drag-times pointer-events-none overflow-visible"
        >
          <div className="flex justify-center">
            <span className="bg-popover text-popover-foreground rounded border px-1.5 py-0.5 text-xs whitespace-nowrap tabular-nums shadow-sm">
              {`${secondOf(dragged.from)} – ${secondOf(dragged.to)}`}
            </span>
          </div>
        </foreignObject>
      </ZIndexLayer>
    </>
  );
}

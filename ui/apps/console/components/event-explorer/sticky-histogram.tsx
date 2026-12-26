'use client';

import { useEffect, useRef, type ReactNode } from 'react';
import { usePlotArea } from 'recharts';

import { ChartFrame } from '@/components/chart-frame';

// How much of its height (px, half of --histogram-height in custom.css) the
// chart loses once the events are scrolled under it
const MAX_SHRINK = 96;

/** Tells the styles of ShrinkingChart (custom.css) where the plot is; in the chart */
export function PlotArea() {
  const mark = useRef<SVGGElement>(null);
  const plot = usePlotArea();
  const height = plot?.height;
  const bottom = plot && plot.y + plot.height;

  useEffect(() => {
    const style = mark.current?.ownerSVGElement?.style;
    if (!style || !height || !bottom) return;
    style.setProperty('--plot-height', String(height));
    style.setProperty('--plot-bottom', `${bottom}px`);
  }, [height, bottom]);

  return <g ref={mark} />;
}

/** The box of the chart in a StickyHistogram; no chart while it loads */
export function ShrinkingChart({ children }: { children?: ReactNode }) {
  return (
    <ChartFrame className="histogram-frame">
      {children && <div className="histogram-chart">{children}</div>}
    </ChartFrame>
  );
}

/**
 * Keeps the card of the histogram and the query in sight under the top bar
 * while the events scroll: the ShrinkingChart in it gets shorter by what is
 * scrolled, up to MAX_SHRINK. Only --shrink is set, on the element, the rest is
 * in custom.css: nothing renders as the page scrolls. It does not stick in a window too low to show events beside it.
 */
export function StickyHistogram({ children }: { children: ReactNode }) {
  const origin = useRef<HTMLDivElement>(null);
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    let shrink = 0;
    const update = () => {
      if (!origin.current || !box.current) return;
      // How far the box is stuck from its place in the page: 0 when it is not
      const stuck =
        box.current.getBoundingClientRect().top - origin.current.getBoundingClientRect().top;
      const next = Math.round(Math.min(Math.max(stuck, 0), MAX_SHRINK));
      if (next === shrink) return;
      shrink = next;
      box.current.style.setProperty('--shrink', String(shrink));
    };
    update();
    window.addEventListener('scroll', update, { passive: true });
    window.addEventListener('resize', update);
    return () => {
      window.removeEventListener('scroll', update);
      window.removeEventListener('resize', update);
    };
  }, []);

  return (
    <>
      {/* The place of the box in the page; absolute: no gap of the layout */}
      <div ref={origin} aria-hidden className="absolute" />
      {/* before: hides the events passing around the rounded card */}
      <div
        ref={box}
        className="sticky-histogram top-[calc(var(--console-bar-height)+0.5rem)] z-10 before:absolute before:-inset-y-2 before:-inset-x-px before:-z-10 before:bg-background [@media(min-height:36rem)]:sticky"
      >
        {children}
      </div>
    </>
  );
}

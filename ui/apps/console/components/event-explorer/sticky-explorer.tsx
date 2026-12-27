'use client';

import { useEffect, useRef, type ReactNode } from 'react';
import { usePlotArea } from 'recharts';

import { ChartFrame } from '@/components/chart-frame';
import { PageLayoutContent } from '@/components/page-layout';

// How far (px) the page scrolls the other way before it counts as a turn: more
// than a finger trembles on a trackpad
const TURN = 10;
// The transition of a turn, --turn in custom.css, and a frame or two
const TURN_MILLIS = 300;
const HIDDEN = 'data-header-hidden';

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

/** The box of the chart in a StickyExplorer; no chart while it loads */
export function ShrinkingChart({ children }: { children?: ReactNode }) {
  return (
    <ChartFrame className="histogram-frame">
      {children && <div className="histogram-chart">{children}</div>}
    </ChartFrame>
  );
}

/**
 * The header of a page, the histogram with its query, and the events under
 * them. The histogram stays in sight, whole at the top of the page and compact
 * as soon as it is scrolled. Scrolling down hides the header, scrolling up,
 * wherever the page is, brings it back. Only attributes and variables are set,
 * on the element, the rest is in custom.css: nothing renders as the page
 * scrolls. Only the header sticks in a window too low to show events beside
 * the histogram.
 */
export function StickyExplorer({
  header,
  histogram,
  children,
}: {
  header: ReactNode;
  histogram: ReactNode;
  children: ReactNode;
}) {
  const root = useRef<HTMLDivElement>(null);
  const head = useRef<HTMLDivElement>(null);
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const [page, top, card] = [root.current, head.current, box.current];
    if (!page || !top || !card) return;

    // Where the page last turned: a turn counts past TURN
    let turn = window.scrollY;
    // The furthest the page scrolls
    let end = Infinity;
    let turning: ReturnType<typeof setTimeout> | undefined;
    // Sets a state of the page, moving to it (data-turning)
    const set = (name: string, on: boolean) => {
      if (page.hasAttribute(name) === on) return;
      page.toggleAttribute('data-turning', true);
      page.toggleAttribute(name, on);
      clearTimeout(turning);
      turning = setTimeout(() => page.removeAttribute('data-turning'), TURN_MILLIS);
    };
    const update = () => {
      // Within the page: a bounce at its ends is not a turn
      const y = Math.max(0, Math.min(window.scrollY, end));
      const hidden = page.hasAttribute(HIDDEN);
      if (hidden ? y > turn : y < turn) turn = y;
      else if (Math.abs(y - turn) > TURN) {
        set(HIDDEN, !hidden);
        turn = y;
      }
      set('data-compact', y >= 1);
    };
    // Written when it changes only: the events under the page inherit it
    const written = new Map<string, number>();
    const write = (name: string, px: number) => {
      if (written.get(name) === px) return;
      written.set(name, px);
      page.style.setProperty(name, `${px}px`);
    };
    // After a layout, never as the page scrolls: it reads the layout
    const measure = () => {
      end = document.documentElement.scrollHeight - window.innerHeight;
      const header = top.offsetHeight;
      // The same whatever the height of the chart is at now
      const chart = card.querySelector('.histogram-frame')?.getBoundingClientRect().height ?? 0;
      const around = Math.round(card.getBoundingClientRect().height - chart);
      write('--header-height', header);
      write('--around-chart', around);
    };
    // The keyboard reaches the controls of a hidden header
    const show = () => {
      set(HIDDEN, false);
      turn = window.scrollY;
      update();
    };
    update();
    // The header wraps on a phone, the conditions of the query on more lines:
    // the page is taller
    const observer = new ResizeObserver(measure);
    observer.observe(page);
    top.addEventListener('focusin', show);
    window.addEventListener('scroll', update, { passive: true });
    window.addEventListener('resize', measure);
    return () => {
      clearTimeout(turning);
      observer.disconnect();
      top.removeEventListener('focusin', show);
      window.removeEventListener('scroll', update);
      window.removeEventListener('resize', measure);
    };
  }, []);

  return (
    <div ref={root} className="sticky-explorer flex min-w-0 flex-col gap-4">
      {/* over the histogram, which passes under it at the end of the page */}
      <div ref={head} className="sticky-header z-11 bg-background">
        {header}
      </div>
      <PageLayoutContent size="full">
        {/* Sized by the content width (sidebar, zoom), not the viewport */}
        <div className="@container flex flex-col gap-6">
          {/* before: hides the events passing under the card, which has no background */}
          <div
            ref={box}
            className="sticky-histogram z-10 before:absolute before:-inset-x-px before:-inset-y-2 before:-z-10 before:bg-background"
          >
            {histogram}
          </div>
          {children}
        </div>
      </PageLayoutContent>
    </div>
  );
}

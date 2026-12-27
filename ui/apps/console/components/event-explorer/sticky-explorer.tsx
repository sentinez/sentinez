'use client';

import { useEffect, useRef, type ReactNode } from 'react';

import { PageLayoutContent } from '@/components/page-layout';

// How far (px) the page scrolls the other way before it counts as a turn: more
// than a finger trembles on a trackpad
const TURN = 10;
// The transition of a turn, --turn in custom.css, and a frame or two
const TURN_MILLIS = 300;
const HIDDEN = 'data-header-hidden';

/**
 * The header of a page, the histogram with its query, and the events under
 * them. The histogram stays in sight. Scrolling down hides the header,
 * scrolling up, wherever the page is, brings it back. Only attributes and
 * variables are set, on the element, the rest is in custom.css: nothing renders
 * as the page scrolls. Only the header sticks in a window too low to show
 * events beside the histogram.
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
    // Hides the header or brings it back, moving to it (data-turning)
    const hide = (on: boolean) => {
      if (page.hasAttribute(HIDDEN) === on) return;
      page.toggleAttribute('data-turning', true);
      page.toggleAttribute(HIDDEN, on);
      clearTimeout(turning);
      turning = setTimeout(() => page.removeAttribute('data-turning'), TURN_MILLIS);
    };
    const update = () => {
      // Within the page: a bounce at its ends is not a turn
      const y = Math.max(0, Math.min(window.scrollY, end));
      const hidden = page.hasAttribute(HIDDEN);
      if (hidden ? y > turn : y < turn) turn = y;
      else if (Math.abs(y - turn) > TURN) {
        hide(!hidden);
        turn = y;
      }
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
      write('--header-height', top.offsetHeight);
      write('--histogram-height', card.offsetHeight);
    };
    // The keyboard reaches the controls of a hidden header
    const show = () => {
      hide(false);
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
    <div ref={root} className="sticky-explorer flex min-w-0 flex-col">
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

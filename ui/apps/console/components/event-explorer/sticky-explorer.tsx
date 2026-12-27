'use client';

import { useEffect, useRef, type ReactNode } from 'react';

import { PageLayoutContent } from '@/components/page-layout';

/**
 * The histogram with its query, and the events under them. The histogram stays
 * in sight, under the header of the page while it shows (useTurningHeader),
 * except in a window too low to show events beside it. Only a variable is set,
 * the rest is in custom.css: nothing renders as the page scrolls.
 */
export function StickyExplorer({
  histogram,
  children,
}: {
  histogram: ReactNode;
  children: ReactNode;
}) {
  const root = useRef<HTMLDivElement>(null);
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const [explorer, card] = [root.current, box.current];
    if (!explorer || !card) return;
    // The conditions of the query wrap on more lines
    const observer = new ResizeObserver(() =>
      explorer.style.setProperty('--histogram-height', `${card.offsetHeight}px`),
    );
    observer.observe(card);
    return () => observer.disconnect();
  }, []);

  return (
    <div ref={root} className="sticky-explorer min-w-0">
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

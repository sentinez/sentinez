'use client';

import { useEffect, useState, type CSSProperties, type ReactNode } from 'react';

import { cn } from '@sentinez/ui/lib/utils';
import { REVEAL } from '@/lib/chart';

/**
 * Shows the chart over time in it left to right, once, when it is first
 * drawn: new data does not animate it. It starts after the chart is drawn: an
 * animation started with it would be half over by the time the first
 * frame is painted. Only this wrapper renders again then, not the chart.
 */
export function ChartReveal({ className, children }: { className?: string; children: ReactNode }) {
  const [drawn, setDrawn] = useState(false);
  useEffect(() => {
    let frame = requestAnimationFrame(() => {
      frame = requestAnimationFrame(() => setDrawn(true));
    });
    return () => cancelAnimationFrame(frame);
  }, []);
  return (
    <div
      className={cn(className, drawn ? REVEAL.shown : REVEAL.hidden)}
      style={REVEAL.style as CSSProperties}
    >
      {children}
    </div>
  );
}

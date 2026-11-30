'use client';

import { useEffect, useState, type CSSProperties, type ReactNode } from 'react';

import { cn } from '@sentinez/ui/lib/utils';
import { BAR_REVEAL } from '@/lib/chart';

/**
 * Shows the bars of the chart in it left to right, once the chart is drawn:
 * an animation started with it would be half over by the time the first
 * frame is painted. Only this wrapper renders again then, not the chart.
 */
export function BarReveal({ className, children }: { className?: string; children: ReactNode }) {
  const [drawn, setDrawn] = useState(false);
  useEffect(() => {
    let frame = requestAnimationFrame(() => {
      frame = requestAnimationFrame(() => setDrawn(true));
    });
    return () => cancelAnimationFrame(frame);
  }, []);
  return (
    <div
      className={cn(className, drawn ? BAR_REVEAL.shown : BAR_REVEAL.hidden)}
      style={BAR_REVEAL.style as CSSProperties}
    >
      {children}
    </div>
  );
}

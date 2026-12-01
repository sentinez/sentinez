'use client';

import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from 'react';

import { cn } from '@sentinez/ui/lib/utils';
import { useCovered } from '@/components/tab-loading';
import { useSeen } from '@/hooks/use-seen';
import { REVEAL, revealMillis, type RevealKind } from '@/lib/chart';

interface Props {
  /** What the chart draws, bars or else */
  kind?: RevealKind;
  className?: string;
  children: ReactNode;
}

/**
 * Shows the chart over time in it (REVEAL), once, when it is first seen:
 * new data does not animate it. It starts after the chart is drawn and on
 * screen, not under the cover of a tab switch nor below the fold: else it
 * would be half over by the time it is seen.
 * Only this wrapper renders again then, not the chart.
 */
export function ChartReveal({ kind = 'line', className, children }: Props) {
  const ref = useRef<HTMLDivElement>(null);
  const covered = useCovered();
  const seen = useSeen(ref, REVEAL.seen, !covered);
  // How long the chart takes to show; null until it starts
  const [millis, setMillis] = useState<number | null>(null);
  const [done, setDone] = useState(false);

  // Two frames on: the chart is drawn
  useEffect(() => {
    const element = ref.current;
    if (!seen || !element) return;
    let frame = requestAnimationFrame(() => {
      frame = requestAnimationFrame(() => setMillis(revealMillis(kind, element.clientWidth)));
    });
    return () => cancelAnimationFrame(frame);
  }, [seen, kind]);

  // The chart is neither clipped nor scaled once it is shown
  useEffect(() => {
    if (millis === null) return;
    const timer = setTimeout(() => setDone(true), millis);
    return () => clearTimeout(timer);
  }, [millis]);

  const phase = millis === null ? 'hidden' : 'shown';
  return (
    <div
      ref={ref}
      className={cn(className, REVEAL.layer, !done && [REVEAL.running, REVEAL[kind][phase]])}
      style={{ '--chart-reveal': `${millis ?? 0}ms` } as CSSProperties}
    >
      {children}
    </div>
  );
}

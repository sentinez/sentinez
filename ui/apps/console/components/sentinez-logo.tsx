'use client';

import { useRef } from 'react';

import { cn } from '@sentinez/ui/lib/utils';

// The bars of the mark, as in _logo/sz-bars.svg and the error pages
// (core/internal/render/logo.templ): [x, y, height]
const BARS: [number, number, number][] = [
  [120, 120, 800],
  [240, 280, 600],
  [360, 360, 480],
  [480, 120, 800],
  [600, 360, 480],
  [720, 280, 600],
  [840, 120, 800],
];

// The official blue of the mark, and the lighter one of the wave: the same
// in both themes
const FILL = '#0504AA';
const WAVE = '#6B6AF2';

// The box of the mark with its margin, and of its bars alone (full)
const VIEW_BOX = '0 0 1040 1040';
const FULL_VIEW_BOX = '120 120 800 800';

// The wave: how long a bar takes, and the delay between two bars
const WAVE_MILLIS = 600;
const STEP_MILLIS = 60;

/**
 * The Sentinéz mark: its bars in the official blue, in both themes; each
 * bar the pointer enters starts a wave of a lighter blue spreading out from
 * it, or with reduced motion only lights the bar
 */
export function SentinezLogo({
  size = 16,
  full,
  className,
}: {
  size?: number;
  /** The bars fill the box, without the margin of the mark: as a button */
  full?: boolean;
  className?: string;
}) {
  const ref = useRef<SVGSVGElement>(null);

  const wave = (from: number) => {
    const svg = ref.current;
    if (!svg || matchMedia('(prefers-reduced-motion: reduce)').matches) return;
    svg.querySelectorAll('rect').forEach((bar, i) =>
      // both ends implicit: a new wave blends from what an earlier one still
      // shows instead of cutting it off
      bar.animate([{ fill: WAVE, offset: 0.5 }], {
        duration: WAVE_MILLIS,
        delay: Math.abs(i - from) * STEP_MILLIS,
        easing: 'ease-in-out',
      }),
    );
  };

  return (
    <svg
      ref={ref}
      xmlns="http://www.w3.org/2000/svg"
      viewBox={full ? FULL_VIEW_BOX : VIEW_BOX}
      width={size}
      height={size}
      role="img"
      aria-label="Sentinéz"
      className={cn('shrink-0', className)}
    >
      {BARS.map(([x, y, height], i) => (
        // the transparent stroke fills the gaps: the wave never drops
        // between bars
        <rect
          key={x}
          x={x}
          y={y}
          width={80}
          height={height}
          fill={FILL}
          stroke="transparent"
          strokeWidth={40}
          // the wave color, as WAVE
          className="motion-reduce:hover:fill-[#6B6AF2]"
          onPointerEnter={() => wave(i)}
        />
      ))}
    </svg>
  );
}

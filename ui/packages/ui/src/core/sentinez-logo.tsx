import type { CSSProperties } from 'react';

import { cn } from '@sentinez/ui/lib/utils';

// The mark: seven bars 80 wide, 40 apart, the tall ones from 120 to 920, as
// in _logo/sz-bars.svg and the error pages (core/internal/render/logo.templ):
// [x, y, height]
const BARS: [number, number, number][] = [
  [120, 120, 800],
  [240, 280, 600],
  [360, 360, 480],
  [480, 120, 800],
  [600, 360, 480],
  [720, 280, 600],
  [840, 120, 800],
];

const CENTER = 3;
// How much longer a stretched bar is, at each end, by default: within the
// margin of the mark (120)
const GROW = 80;

// How long a bar takes to stretch, and the delay from one bar to the next,
// out from the center
const STRETCH_MILLIS = 450;
const STEP_MILLIS = 60;
const LOOP_MILLIS = 1600;

// The box of the mark with its margin
const VIEW_BOX = '0 0 1040 1040';

/**
 * The box of the bars alone, and room for them to stretch by grow: the tall
 * bars fill it once stretched, never past it
 */
function fullViewBox(grow: number) {
  return `${120 - grow} ${120 - grow} ${800 + 2 * grow} ${800 + 2 * grow}`;
}

/**
 * Every bar stretches by grow at both ends, about its own middle: the center
 * bar first, then the bars beside it, out to the edges
 */
function barStyle(height: number, i: number, grow: number) {
  return {
    '--sz-scale': (height + 2 * grow) / height,
    '--sz-delay': `${Math.abs(i - CENTER) * STEP_MILLIS}ms`,
    transformOrigin: '50% 50%',
  } as CSSProperties;
}

// Plain CSS, inside the svg: no Tailwind scan of this package, no script,
// so the mark animates in a server page and in a static Astro one too. Only
// with motion allowed.
const CSS = `
.sz-logo{overflow:visible}
.sz-logo rect{transform-box:fill-box}
@media (prefers-reduced-motion:no-preference){
.sz-logo[data-animate=hover] rect{transition:transform ${STRETCH_MILLIS}ms cubic-bezier(.34,1.56,.64,1) var(--sz-delay)}
.sz-logo[data-animate=hover]:hover rect,.sz-logo-trigger:hover .sz-logo[data-animate=hover] rect,.sz-logo-trigger:focus-visible .sz-logo[data-animate=hover] rect{transform:scaleY(var(--sz-scale))}
.sz-logo[data-animate=loop] rect{animation:sz-logo-stretch ${LOOP_MILLIS}ms cubic-bezier(.65,0,.35,1) var(--sz-delay) infinite}
}
@keyframes sz-logo-stretch{0%,15%,85%,100%{transform:none}40%,60%{transform:scaleY(var(--sz-scale))}}
`;

/**
 * The Sentinéz mark. Its bars stretch at both ends, the center one first,
 * then out to the edges: when the pointer is over the mark, or over an
 * ancestor of class `sz-logo-trigger` (a link around the mark and its name),
 * or (`animate="loop"`) over and over, as a loading sign.
 */
export function SentinezLogo({
  size = 16,
  full,
  grow = GROW,
  fill = '#0504AA',
  animate = 'hover',
  label = 'Sentinéz',
  className,
}: {
  /** Width and height in px; a size class of className wins */
  size?: number;
  /**
   * The bars fill the box, without the margin of the mark, as a button; the
   * box keeps room for them to stretch, so they never leave it
   */
  full?: boolean;
  /** How much a bar stretches at each end, of the 800 of a tall bar */
  grow?: number;
  /** The official blue in both themes; `currentColor` to follow the text */
  fill?: string;
  animate?: 'hover' | 'loop' | 'none';
  /** Its accessible name; empty when the text beside it says it already */
  label?: string;
  className?: string;
}) {
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox={full ? fullViewBox(grow) : VIEW_BOX}
      width={size}
      height={size}
      data-animate={animate}
      {...(label ? { role: 'img', 'aria-label': label } : { 'aria-hidden': true })}
      className={cn('sz-logo shrink-0', className)}
    >
      <style>{CSS}</style>
      {BARS.map(([x, y, height], i) => (
        <rect key={x} x={x} y={y} width={80} height={height} fill={fill} style={barStyle(height, i, grow)} />
      ))}
    </svg>
  );
}

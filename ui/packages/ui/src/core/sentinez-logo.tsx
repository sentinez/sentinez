import type { CSSProperties } from 'react';

import { cn } from '@sentinez/ui/lib/utils';

type Bar = [x: number, y: number, height: number];

// The mark: seven bars 80 wide, 40 apart, the tall ones from 120 to 920, as
// in _logo/sz-bars.svg and the error pages (core/internal/render/logo.templ):
// [x, y, height]
export const BARS: Bar[] = [
  [120, 120, 800],
  [240, 280, 600],
  [360, 360, 480],
  [480, 120, 800],
  [600, 360, 480],
  [720, 280, 600],
  [840, 120, 800],
];

// The mark redrawn on whole pixels, as in _logo/sz-<size>.svg: the large one
// scaled down to these sizes blurs. [width, [x, y, height] of each bar]
const PIXEL_CUTS: Record<number, [number, Bar[]]> = {
  16: [
    1,
    [
      [1, 1, 13],
      [3, 4, 9],
      [5, 5, 7],
      [7, 1, 13],
      [9, 5, 7],
      [11, 4, 9],
      [13, 1, 13],
    ],
  ],
  24: [
    2,
    [
      [2, 2, 20],
      [5, 6, 15],
      [8, 8, 12],
      [11, 2, 20],
      [14, 8, 12],
      [17, 6, 15],
      [20, 2, 20],
    ],
  ],
  32: [
    3,
    [
      [2, 2, 27],
      [6, 7, 21],
      [10, 10, 16],
      [14, 2, 27],
      [18, 10, 16],
      [22, 7, 21],
      [26, 2, 27],
    ],
  ],
  48: [
    4,
    [
      [4, 4, 40],
      [10, 12, 30],
      [16, 16, 24],
      [22, 4, 40],
      [28, 16, 24],
      [34, 12, 30],
      [40, 4, 40],
    ],
  ],
};

const CENTER = 3;
// How much longer a stretched bar is, at each end, by default: within the
// margin of the mark (120)
const GROW = 80;

// How long a bar takes to stretch, and the delay from one bar to the next,
// out from the center
const STRETCH_MILLIS = 450;
const STEP_MILLIS = 60;
const LOOP_MILLIS = 1600;
// How wide a music bar is, of a bar of the mark: as wide as the gap beside it
const LEVEL_WIDTH = 0.75;

/** The levels (`animate="level"`) of the bars of the mark at rest */
export const LEVEL_REST = BARS.map(([, , height]) => height / BARS[CENTER]![2]);
/** The level of a music bar as high as wide: a dot */
export const LEVEL_DOT = (80 * LEVEL_WIDTH) / BARS[CENTER]![2];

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

/**
 * Turns a bar into a music bar: thinner, with round ends, and as high as the
 * level its parent sets, about the middle of the tall bars. Its geometry and
 * not a scale, which would flatten the round ends
 */
function levelStyle(x: number, width: number, i: number, [, tallY, tall]: Bar) {
  const thin = width * LEVEL_WIDTH;
  const height = `var(--sz-level-${i}, 0) * ${tall}px`;
  return {
    x: `${x + (width - thin) / 2}px`,
    y: `calc(${tallY + tall / 2}px - ${height} / 2)`,
    width: `${thin}px`,
    height: `calc(${height})`,
    rx: `${thin / 2}px`,
  } as CSSProperties;
}

// Plain CSS, inside the svg: no Tailwind scan of this package, no script,
// so the mark animates in a server page and in a static Astro one too. Only
// with motion allowed.
const CSS = `
.sz-logo{overflow:visible}
.sz-logo rect{transform-box:fill-box}
@media (prefers-reduced-motion:no-preference){
.sz-logo[data-animate=hover] rect{transition:transform ${STRETCH_MILLIS}ms cubic-bezier(.34,1.56,.64,1) var(--sz-delay),x .3s,y .3s,width .3s,height .3s,rx .3s}
.sz-logo[data-animate=hover]:hover rect,.sz-logo-trigger:hover .sz-logo[data-animate=hover] rect,.sz-logo-trigger:focus-visible .sz-logo[data-animate=hover] rect{transform:scaleY(var(--sz-scale))}
.sz-logo[data-animate=loop] rect{animation:sz-logo-stretch ${LOOP_MILLIS}ms cubic-bezier(.65,0,.35,1) var(--sz-delay) infinite}
}
@keyframes sz-logo-stretch{0%,15%,85%,100%{transform:none}40%,60%{transform:scaleY(var(--sz-scale))}}
`;

/**
 * The Sentinéz mark. Its bars stretch at both ends, the center one first,
 * then out to the edges: when the pointer is over the mark, or over an
 * ancestor of class `sz-logo-trigger` (a link around the mark and its name),
 * or (`animate="loop"`) over and over, as a loading sign. With
 * `animate="level"` they are round music bars instead, about one middle, as
 * high as the parent sets `--sz-level-0` (the left bar) to `--sz-level-6`: 1 is
 * a tall bar of the mark.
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
  /**
   * Width and height in px; a size class of className wins. 16, 24, 32 and
   * 48 are drawn on whole pixels, so prefer them for a small mark
   */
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
  animate?: 'hover' | 'loop' | 'level' | 'none';
  /** Its accessible name; empty when the text beside it says it already */
  label?: string;
  className?: string;
}) {
  const cut = full ? undefined : PIXEL_CUTS[size];
  const [width, bars] = cut ?? [80, BARS];
  // grow is of the 800 of a tall bar: bring it to the units of the cut
  const barGrow = (grow * bars[CENTER]![2]) / 800;

  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox={cut ? `0 0 ${size} ${size}` : full ? fullViewBox(grow) : VIEW_BOX}
      width={size}
      height={size}
      data-animate={animate}
      {...(label ? { role: 'img', 'aria-label': label } : { 'aria-hidden': true })}
      className={cn('sz-logo shrink-0', className)}
    >
      <style>{CSS}</style>
      {bars.map(([x, y, height], i) => (
        <rect
          key={x}
          x={x}
          y={y}
          width={width}
          height={height}
          fill={fill}
          style={{
            ...barStyle(height, i, barGrow),
            ...(animate === 'level' && levelStyle(x, width, i, bars[CENTER]!)),
          }}
        />
      ))}
    </svg>
  );
}

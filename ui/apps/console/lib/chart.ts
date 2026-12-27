import type { ChartConfig } from '@sentinez/ui/components/chart';
import type { BarProps, LineProps, XAxisProps, YAxisProps } from 'recharts';

// The line between the points of a chart: 'linear' straight with sharp
// corners, 'monotone' smooth, 'step' in steps
type Curve = NonNullable<LineProps['type']>;

// The line of every chart
export const CURVE = 'linear' satisfies Curve;

// The chart palette, the --chart-N tokens of packages/ui globals.css: the
// shades of the brand blue. Series of a meaning of their own
// (HTTP status, rule action) take STATUS_COLORS (event-explorer/status).
export const CHART_COLORS = [
  'var(--chart-1)',
  'var(--chart-2)',
  'var(--chart-3)',
  'var(--chart-4)',
  'var(--chart-5)',
] as const;

// The colors of the series of a chart split by an identity (an upstream, a
// path): distinct hues in a fixed order, which passes the color blindness
// checks between neighbours on both themes. No 9th: the others fold into
// OTHER_COLOR
export const SERIES_COLORS = [
  'var(--color-blue-500)',
  'var(--color-orange-500)',
  'var(--color-teal-600)',
  'var(--color-amber-600)',
  'var(--color-pink-500)',
  'var(--color-green-600)',
  'var(--color-violet-500)',
  'var(--color-red-500)',
] as const;
export const OTHER_COLOR = 'var(--color-zinc-400)';

// A chart as large as its parent, whatever its ratio
export const FILL_CLASS = 'aspect-auto h-full w-full';

// The animation of a pie, by recharts, only when it is first drawn: new data
// does not animate it
export const PIE_ANIMATION = {
  animationBegin: 0,
  animationDuration: 1200,
  animationEasing: 'ease-in-out',
} as const;

// The charts over time are shown by CSS (ChartReveal), not by recharts
// (isAnimationActive off): it would animate new data too, and render each of
// the hundreds of bars again on every frame, too slow to be smooth. Lines and
// areas are shown left to right. Bars grow from their axis, all at once as one
// layer: an edge going over bars and the gaps between them would blink.
export const REVEAL = {
  // A layer of its own, kept: the text and the bars would be drawn otherwise
  // as the layers of the animation come and go, a blink at both ends of it
  layer: 'motion-safe:will-change-transform',
  // Until it is shown: no hover, which draws a bar of its own over the others
  running: 'motion-safe:pointer-events-none',
  // Almost a steady speed, only its ends eased: a chart starting at full
  // speed (ease-out) is a blur
  line: {
    hidden:
      'motion-safe:[&_:is(.recharts-line,.recharts-area)]:[clip-path:inset(0_100%_0_0)_view-box]',
    shown:
      'motion-safe:[&_:is(.recharts-line,.recharts-area)]:[clip-path:inset(0)_view-box] motion-safe:[&_:is(.recharts-line,.recharts-area)]:[transition:clip-path_var(--chart-reveal)_cubic-bezier(0.4,0.3,0.6,0.7)]',
  },
  // The axis is the bottom of the bars; they start fast and settle
  bar: {
    hidden:
      'motion-safe:[&_g:has(>.recharts-bar)]:[transform-box:fill-box] motion-safe:[&_g:has(>.recharts-bar)]:origin-bottom motion-safe:[&_g:has(>.recharts-bar)]:[transform:scaleY(0)]',
    shown:
      'motion-safe:[&_g:has(>.recharts-bar)]:[transform-box:fill-box] motion-safe:[&_g:has(>.recharts-bar)]:origin-bottom motion-safe:[&_g:has(>.recharts-bar)]:[transform:scaleY(1)] motion-safe:[&_g:has(>.recharts-bar)]:[transition:transform_var(--chart-reveal)_cubic-bezier(0.22,1,0.36,1)]',
  },
  // The part of the chart on screen when it starts
  seen: { threshold: 0.2 },
} as const;
export type RevealKind = 'line' | 'bar';

// How long a chart width px wide takes to show: bars always as long,
// a line or an area so that its edge moves at most REVEAL_SPEED
// px/s, about 12px a frame, slow enough for the eye to follow
const REVEAL_SPEED = 700;
const MIN_REVEAL_MILLIS = 900;
const MAX_REVEAL_MILLIS = 1800;
const BAR_REVEAL_MILLIS = 700;
export const revealMillis = (kind: RevealKind, width: number) =>
  kind === 'bar'
    ? BAR_REVEAL_MILLIS
    : Math.round(
        Math.min(Math.max((width / REVEAL_SPEED) * 1000, MIN_REVEAL_MILLIS), MAX_REVEAL_MILLIS),
      );

// The placeholder of a chart (ChartFrame): it fades out as the chart is shown
export const PLACEHOLDER = {
  className: 'pointer-events-none absolute inset-0 rounded-md bg-muted',
  fading: 'opacity-0 transition-opacity duration-500 ease-out',
} as const;

// The margin of a chart with axes: room on the right for the last tick
export const CHART_MARGIN = { top: 8, bottom: 0, left: 0, right: 8 } as const;

// A sparkline (no axes) in a card: a line only, 40px tall (h-10), as wide as
// the card. Its first render takes initialDimension before the container is
// measured: the default (320x200) would stretch the card until then.
const SPARKLINE_WIDTH = 184;
export const SPARKLINE = {
  className: 'aspect-auto h-10 w-full',
  // the box of the chart, and of its "no data" text: the chart height
  boxClassName: 'flex h-10 w-full items-center',
  // the frame of the chart: the same box
  frameClassName: 'h-10 w-full',
  initialDimension: { width: SPARKLINE_WIDTH, height: 40 },
  margin: { top: 4, bottom: 4, left: 2, right: 2 },
  curve: CURVE,
  strokeWidth: 2.5,
  activeDot: { r: 3 },
  // The tooltip floats above the chart, tooltipWidth wide and on one line (the
  // hour left, the count right, no series name: it would not fit), so the
  // hovered point stays in sight
  tooltip: {
    position: { x: 0, y: -32 },
    allowEscapeViewBox: { x: true, y: true },
    offset: 0,
  },
  tooltipWidth: SPARKLINE_WIDTH,
  tooltipClassName:
    'flex items-center justify-between gap-3 rounded-lg border border-border/50 bg-background px-2 py-1 text-xs whitespace-nowrap shadow-md',
} as const;

// An activity graph, a square per day; sizes in px
export const ACTIVITY = {
  // A square and the step to the next one
  year: { cell: 12, step: 15 },
  month: { cell: 16, step: 19 },
  legendCell: 12,
  radius: 2,
  // The row of the names above the squares
  labelHeight: 16,
  labelClassName: 'fill-muted-foreground text-[10px]',
  // From a day without data to the busiest ones, as many as activityLevels
  // (lib/recap) gives; one hue that reads on both themes
  levels: [
    { fill: 'var(--muted)' },
    { fill: CHART_COLORS[1], fillOpacity: 0.3 },
    { fill: CHART_COLORS[1], fillOpacity: 0.5 },
    { fill: CHART_COLORS[1], fillOpacity: 0.75 },
    { fill: CHART_COLORS[1], fillOpacity: 1 },
  ],
} as const;

// The time axis of a chart, without line or ticks: its labels left out as
// they would overlap, at least minTickGap (px) apart whatever the width of
// the chart and the number of buckets
export const X_AXIS = {
  dataKey: 'time',
  tickLine: false,
  axisLine: false,
  tickMargin: 8,
  minTickGap: 32,
} as const satisfies Partial<XAxisProps>;

// The count axis of a chart: whole numbers only
export const Y_AXIS = {
  tickLine: false,
  axisLine: false,
  width: 40,
  allowDecimals: false,
} as const satisfies Partial<YAxisProps>;

// The value axis of a chart of any metric: room for a unit, decimals kept
export const VALUE_AXIS = {
  ...Y_AXIS,
  width: 56,
  allowDecimals: true,
} as const satisfies Partial<YAxisProps>;

// The share axis of a 100% chart: 0 to 100, every fifth
export const PERCENT_AXIS = {
  ...Y_AXIS,
  domain: [0, 100],
  ticks: [0, 20, 40, 60, 80, 100],
} as const satisfies Partial<YAxisProps>;

// The grid of a chart with axes: the horizontal lines only
export const GRID = { vertical: false } as const;

// The lines and areas of a chart of several series
export const LINE = {
  type: CURVE,
  strokeWidth: 3,
  isAnimationActive: false,
} as const satisfies Partial<LineProps>;
export const AREA = {
  type: CURVE,
  strokeWidth: 2,
  isAnimationActive: false,
} as const;

// The fill of an area: lighter over the others than stacked on them
export const areaOpacity = (stacked: boolean) => (stacked ? 0.3 : 0.1);

// A line shows no point on its own: the points of one of at most as many
// are drawn
export const DOTTED_POINTS = 2;

export const BAR = { isAnimationActive: false } as const satisfies Partial<BarProps>;
// The gap on each side of a bar of the histogram of the logs, of the width of
// its bucket: about 2px between the bars of an hour, a bar a minute
export const HISTOGRAM_BAR_GAP = '6%';

// A chart of horizontal bars, one per group, the greatest first: the names
// of the groups on the left, cut past RANK_NAME_CHARS; the value of each at
// the end of its bar, in the right margin
export const RANK_MARGIN = { top: 0, bottom: 0, left: 0, right: 56 } as const;
export const RANK_NAME_CHARS = 24;
export const RANK_NAME_AXIS = {
  ...Y_AXIS,
  type: 'category',
  dataKey: 'label',
  width: 160,
} as const satisfies Partial<YAxisProps>;
export const RANK_VALUE_AXIS = {
  type: 'number',
  tickLine: false,
  axisLine: false,
  allowDecimals: true,
} as const satisfies Partial<XAxisProps>;
// The grid of a chart of horizontal bars: the vertical lines only
export const RANK_GRID = { horizontal: false } as const;
export const RANK_BAR = {
  isAnimationActive: false,
  maxBarSize: 24,
  radius: [0, 2, 2, 0],
} as const satisfies Partial<BarProps>;
export const RANK_LABEL_CLASS = 'fill-foreground text-[10px] font-medium tabular-nums';

// The corners of a bar: rounded at its top. That of a BarStack when it is
// stacked, not of its series: any of them may be the top one of a bucket
export const BAR_RADIUS: [number, number, number, number] = [3, 3, 0, 0];

// The gap between the bars of a stack: the background of the card
export const STACK_GAP = {
  stroke: 'var(--card)',
  strokeWidth: 1,
} as const satisfies Partial<BarProps>;

// A pie: a donut, its parts apart by the background of the card; animated by
// recharts (useFirstAnimation)
export const PIE = {
  innerRadius: '55%',
  outerRadius: '90%',
  stroke: 'var(--card)',
  strokeWidth: 2,
  ...PIE_ANIMATION,
} as const;

// The legend of a chart of several series, its names truncated
export const LEGEND_CLASS = 'flex-wrap gap-x-4 gap-y-1 [&>div]:max-w-48 [&>div]:truncate';

// The color of a series in a legend, as the ones of ChartLegendContent
export const LEGEND_SWATCH = 'size-2 shrink-0 rounded-[2px]';

// The unique visitors chart of a resource (tenant/resource page): an area
// per hour, its axes, and the least height of its frame: as tall as
// the card content, the stats row (~4.5rem with its gap) and the chart
export const RESOURCE_CHART = {
  className: 'aspect-auto h-64 w-full',
  frameClassName: 'min-h-80',
  margin: CHART_MARGIN,
  // the first and last labels kept
  xAxis: { ...X_AXIS, interval: 'preserveStartEnd' },
  yAxis: { ...Y_AXIS, width: 36 },
  curve: CURVE,
  strokeWidth: 4,
  fillOpacity: 0,
} as const;

// The tooltip of every chart: at once beside the pointer, it does not slide there
export const TOOLTIP = { isAnimationActive: false } as const;

// The tooltip cursor of a bar chart: a shade over the hovered bucket
export const BAR_CURSOR = { fill: 'var(--muted)', opacity: 0.6 } as const;

// The opacity of the bars of the buckets not selected
export const DIMMED_OPACITY = 0.35;

// A series of a chart: its key in the data, label and color
export type ChartSeries = { id: string; label: string; color: string };

// The chart config of series, keyed by their id: each color is then
// var(--color-<id>) inside the ChartContainer
export function seriesConfig(series: readonly ChartSeries[]): ChartConfig {
  return Object.fromEntries(series.map((s) => [s.id, { label: s.label, color: s.color }]));
}

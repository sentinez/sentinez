import {
  ChartHeight,
  ChartMetric,
  ChartPanel as Panel,
  ChartQuery,
  ChartType,
} from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import { filterParam } from '@/components/event-explorer/types';
import type { ChartLine } from '@/components/dashboard/use-chart';
import type { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import type messages from '@/messages/en.json';

// The messages that name a page, a panel or one of its lines: those
// without an argument
export type MessageKey = Exclude<
  keyof (typeof messages)['Metrics'],
  'perSecond' | 'perMinute' | 'peakAt'
>;
// The queries of the lines drawn when those of a panel have only zeros
type Fallback = Partial<ChartQuery>[];
// A line of a panel of several queries
type Line = ChartLine & { name: MessageKey };

/** The filters of the events whose field holds value, of an enum */
export const where = (field: string, value: number) => [
  filterParam({ field, value: String(value) }),
];

/** The makers of the cards of a metrics page, of the events of kind */
export function cardsOf(kind: EventKind) {
  const queryOf = (query: Partial<ChartQuery>) =>
    ChartQuery.fromPartial({ kind, limit: 5, ...query });

  // A panel of a query, or of the lines of several
  const panel = (
    title: MessageKey,
    type: ChartType,
    width: number,
    query: Partial<ChartQuery>,
    height = ChartHeight.CHART_HEIGHT_MEDIUM,
    series?: Line[],
    fallback?: Fallback,
  ) => ({
    title,
    series,
    fallback: fallback?.map((q) => [queryOf(q)]),
    panel: Panel.fromPartial({ id: title, type, width, height, query: queryOf(query) }),
  });

  // A small panel of one number
  const stat = (
    title: MessageKey,
    width: number,
    query: Partial<ChartQuery>,
    fallback?: Partial<ChartQuery>,
  ) =>
    panel(
      title,
      ChartType.CHART_TYPE_STAT,
      width,
      query,
      ChartHeight.CHART_HEIGHT_SMALL,
      undefined,
      fallback && [fallback],
    );

  // A panel of one line per query: the first is that of the panel
  const lines = (
    title: MessageKey,
    width: number,
    series: [MessageKey, Partial<ChartQuery>][],
    fallback?: Fallback,
  ) =>
    panel(
      title,
      ChartType.CHART_TYPE_LINE,
      width,
      series[0]?.[1] ?? {},
      ChartHeight.CHART_HEIGHT_MEDIUM,
      series.map(([name, query]) => ({ name, queries: [queryOf(query)] })),
      fallback,
    );

  // The card of the busiest bucket of the events
  const peak = (title: MessageKey, width: number) => ({
    title,
    width,
    query: ChartQuery.fromPartial({ kind, metric: ChartMetric.CHART_METRIC_COUNT }),
  });

  return { panel, stat, lines, peak };
}

type Cards = ReturnType<typeof cardsOf>;

export type Card = ReturnType<Cards['panel']> | ReturnType<Cards['peak']>;

// The types and metrics the pages of metrics draw
export const LINE = ChartType.CHART_TYPE_LINE;
export const HBAR = ChartType.CHART_TYPE_BAR_HORIZONTAL;
export const AREA = ChartType.CHART_TYPE_AREA;
// Counts that add up, stacked, in buckets as wide as the bars need
export const BAR = ChartType.CHART_TYPE_BAR;
export const PIE = ChartType.CHART_TYPE_PIE;
export const PERCENT = ChartType.CHART_TYPE_AREA_PERCENT;
export const {
  CHART_METRIC_COUNT: COUNT,
  CHART_METRIC_COUNT_DISTINCT: DISTINCT,
  CHART_METRIC_SUM: SUM,
  CHART_METRIC_AVG: AVG,
  CHART_METRIC_MAX: MAX,
  CHART_METRIC_P50: P50,
  CHART_METRIC_P95: P95,
  CHART_METRIC_P99: P99,
} = ChartMetric;

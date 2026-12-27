import { cn } from '@sentinez/ui/lib/utils';
import {
  ChartHeight,
  ChartMetric,
  ChartPanel,
  ChartType,
  type ChartSource,
} from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import { EventKind } from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import { QUANTILES } from '@/lib/api/analytic/common';

// The most panels of a dashboard, as the API bounds them
export const MAX_PANELS = 24;
// The most filters of a chart, as the API bounds them
export const MAX_FILTERS = 10;
// The groups a chart can show: at most as many as SERIES_COLORS
export const GROUP_LIMITS = [3, 5, 8];

export const KINDS = [
  { key: 'ingress', value: EventKind.EVENT_KIND_HTTP_INGRESS },
  { key: 'egress', value: EventKind.EVENT_KIND_HTTP_EGRESS },
  { key: 'secRule', value: EventKind.EVENT_KIND_SECRULE },
  { key: 'rateLimit', value: EventKind.EVENT_KIND_SECRATELIMIT },
  { key: 'ruleset', value: EventKind.EVENT_KIND_SECRULESET },
  { key: 'trafficRule', value: EventKind.EVENT_KIND_TRAFFICRULE },
  { key: 'cdnRule', value: EventKind.EVENT_KIND_CDNRULE },
  { key: 'waitingRoom', value: EventKind.EVENT_KIND_WAITINGROOM },
  { key: 'bandwidth', value: EventKind.EVENT_KIND_BANDWIDTH },
] as const;

export const METRICS = [
  { key: 'count', value: ChartMetric.CHART_METRIC_COUNT },
  { key: 'distinct', value: ChartMetric.CHART_METRIC_COUNT_DISTINCT },
  { key: 'sum', value: ChartMetric.CHART_METRIC_SUM },
  { key: 'avg', value: ChartMetric.CHART_METRIC_AVG },
  { key: 'min', value: ChartMetric.CHART_METRIC_MIN },
  { key: 'max', value: ChartMetric.CHART_METRIC_MAX },
  { key: 'p50', value: ChartMetric.CHART_METRIC_P50 },
  { key: 'p90', value: ChartMetric.CHART_METRIC_P90 },
  { key: 'p95', value: ChartMetric.CHART_METRIC_P95 },
  { key: 'p99', value: ChartMetric.CHART_METRIC_P99 },
] as const;

/** Whether a metric is a percentile: of the measures with percentiles only */
export const isPercentile = (metric: ChartMetric) => metric in QUANTILES;

export const TYPES = [
  { key: 'line', value: ChartType.CHART_TYPE_LINE },
  { key: 'area', value: ChartType.CHART_TYPE_AREA },
  { key: 'percent', value: ChartType.CHART_TYPE_AREA_PERCENT },
  { key: 'bar', value: ChartType.CHART_TYPE_BAR },
  { key: 'hbar', value: ChartType.CHART_TYPE_BAR_HORIZONTAL },
  { key: 'pie', value: ChartType.CHART_TYPE_PIE },
  { key: 'table', value: ChartType.CHART_TYPE_TABLE },
  { key: 'stat', value: ChartType.CHART_TYPE_STAT },
] as const;

// Literal classes, so tailwind sees them
export const WIDTHS = [
  { key: 'quarter', value: 3, className: 'md:col-span-3' },
  { key: 'third', value: 4, className: 'md:col-span-4' },
  { key: 'half', value: 6, className: 'md:col-span-6' },
  { key: 'twoThirds', value: 8, className: 'md:col-span-8' },
  { key: 'threeQuarters', value: 9, className: 'md:col-span-9' },
  { key: 'full', value: 12, className: 'md:col-span-12' },
] as const;

export const HEIGHTS = [
  { key: 'small', value: ChartHeight.CHART_HEIGHT_SMALL, className: 'h-36' },
  { key: 'medium', value: ChartHeight.CHART_HEIGHT_MEDIUM, className: 'h-64' },
  { key: 'large', value: ChartHeight.CHART_HEIGHT_LARGE, className: 'h-96' },
] as const;

/** The class of a width (columns of 12): the narrowest preset holding it */
export const widthClassOf = (width: number) =>
  (WIDTHS.find((w) => w.value >= width) ?? WIDTHS[5]).className;

const heightClassOf = (height: ChartHeight) =>
  (HEIGHTS.find((h) => h.value === height) ?? HEIGHTS[1]).className;

/** The class of the height of a panel: a number needs little of a phone */
export const panelHeightClassOf = ({ type, height }: Pick<ChartPanel, 'type' | 'height'>) =>
  cn(heightClassOf(height), type === ChartType.CHART_TYPE_STAT && 'max-md:h-24');

/** Whether a type draws its series over time */
export const isOverTime = (type: ChartType) =>
  type === ChartType.CHART_TYPE_LINE ||
  type === ChartType.CHART_TYPE_AREA ||
  type === ChartType.CHART_TYPE_AREA_PERCENT ||
  type === ChartType.CHART_TYPE_BAR;

/** Whether a type draws the parts of a whole: a pie, a 100% area */
const isShare = (type: ChartType) =>
  type === ChartType.CHART_TYPE_PIE || type === ChartType.CHART_TYPE_AREA_PERCENT;

/** Whether the values of the series add up to the whole: stacks and pies */
export const isAdditive = (metric: ChartMetric) =>
  metric === ChartMetric.CHART_METRIC_COUNT || metric === ChartMetric.CHART_METRIC_SUM;

/** The fields a metric of a source applies to; none for a count */
export function metricFields(source: ChartSource | undefined, metric: ChartMetric) {
  if (!source || metric === ChartMetric.CHART_METRIC_COUNT) return [];
  if (metric === ChartMetric.CHART_METRIC_COUNT_DISTINCT) {
    return source.dimensions.filter((d) => !d.array);
  }
  return isPercentile(metric) ? source.measures.filter((m) => m.percentiles) : source.measures;
}

/** The metrics a source has fields for */
export const metricsOf = (source: ChartSource | undefined) =>
  METRICS.filter(
    (m) => m.value === ChartMetric.CHART_METRIC_COUNT || metricFields(source, m.value).length > 0,
  );

/** The types that draw a metric: a pie or a 100% area only of parts of a whole */
export const typesOf = (metric: ChartMetric) =>
  TYPES.filter((t) => !isShare(t.value) || isAdditive(metric));

export const createEmptyPanel = (): ChartPanel =>
  ChartPanel.fromPartial({
    id: crypto.randomUUID(),
    type: ChartType.CHART_TYPE_LINE,
    width: 6,
    height: ChartHeight.CHART_HEIGHT_MEDIUM,
    query: {
      kind: EventKind.EVENT_KIND_HTTP_INGRESS,
      metric: ChartMetric.CHART_METRIC_COUNT,
      limit: 5,
    },
  });

/**
 * panel made one the API accepts, after a change of its source, metric or
 * type: what does not apply any more goes back to a default.
 */
export function normalizePanel(panel: ChartPanel, source: ChartSource | undefined): ChartPanel {
  const query = panel.query ?? createEmptyPanel().query!;
  // the sources are not loaded yet: nothing to check against
  if (!source) return { ...panel, query };
  const metric = metricsOf(source).some((m) => m.value === query.metric)
    ? query.metric
    : ChartMetric.CHART_METRIC_COUNT;
  const fields = metricFields(source, metric);
  const type = typesOf(metric).some((t) => t.value === panel.type)
    ? panel.type
    : ChartType.CHART_TYPE_TABLE;
  const isDimension = (name: string) => source.dimensions.some((d) => d.name === name);
  const groupBy =
    type !== ChartType.CHART_TYPE_STAT && isDimension(query.groupBy) ? query.groupBy : '';
  return {
    ...panel,
    type,
    query: {
      ...query,
      metric,
      groupBy,
      field: fields.some((f) => f.name === query.field) ? query.field : (fields[0]?.name ?? ''),
    },
  };
}

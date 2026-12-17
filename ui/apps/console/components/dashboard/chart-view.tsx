'use client';

import { memo, useMemo, useState } from 'react';
import { useFormatter, useTranslations } from 'next-intl';
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  Line,
  LineChart,
  Pie,
  PieChart,
  XAxis,
  YAxis,
} from 'recharts';

import {
  ChartContainer,
  ChartLegend,
  ChartLegendContent,
  ChartTooltip,
  ChartTooltipContent,
} from '@sentinez/ui/components/chart';
import { cn } from '@sentinez/ui/lib/utils';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@sentinez/ui/components/table';
import {
  ChartType,
  type ChartQuery,
  type QueryChartResponse,
} from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import type { HistogramResolution } from '@sentinez/proto/sentinez/types/v1/known';
import { ChartReveal } from '@/components/chart-reveal';
import { CompactTooltipContent, TooltipRow } from '@/components/chart-tooltip';
import { DATE_TIME_ZONE, tickFormatOf } from '@/lib/time-range';
import { useFirstAnimation } from '@/hooks/use-first-animation';
import { useRangeDrag } from '@/components/range-drag';
import { bucketMillisOf } from '@/lib/api/analytic';
import {
  AREA,
  BAR,
  BAR_CURSOR,
  CHART_MARGIN,
  DOTTED_POINTS,
  FILL_CLASS,
  GRID,
  LEGEND_CLASS,
  LINE,
  PIE,
  STACK_GAP,
  VALUE_AXIS,
  X_AXIS,
  areaOpacity,
  barRadius,
  seriesConfig,
} from '@/lib/chart';
import { isAdditive } from './chart-model';
import {
  drawnSeries,
  inColorOrder,
  soleValue,
  timeRows,
  type DrawnSeries,
  type TimeRow,
} from './chart-series';
import { useChartLabels } from './use-chart-labels';

interface Props {
  type: ChartType;
  query: ChartQuery;
  data: QueryChartResponse;
  resolution: HistogramResolution;
  /** A drag over a chart over time: the range it went over, to the second */
  onSelectRange?: (from: number, to: number) => void;
}

/**
 * A chart of the series of a query, the size of its parent. Drawn again only
 * for another chart: a page draws many of them.
 */
export const ChartView = memo(function ChartView({
  type,
  query,
  data,
  resolution,
  onSelectRange,
}: Props) {
  const t = useTranslations('Dashboard');
  const labels = useChartLabels();
  const series = useMemo(
    () => drawnSeries(query, data, labels, t('other')),
    [query, data, labels, t],
  );
  const ordered = useMemo(() => inColorOrder(series), [series]);
  const number = (n: number) => labels.number(n, data.unit);

  // A count of none is 0: a chart without a value has no event at all
  const empty = useMemo(
    () => series.every((s) => s.points.every((p) => p.empty || p.value === 0)),
    [series],
  );
  if (empty && type !== ChartType.CHART_TYPE_STAT) {
    return (
      <p className="flex h-full items-center justify-center text-sm text-muted-foreground">
        {t('noData')}
      </p>
    );
  }

  switch (type) {
    case ChartType.CHART_TYPE_STAT:
      return <Stat series={series} number={number} />;
    case ChartType.CHART_TYPE_TABLE:
      return (
        <ValueTable
          series={series}
          number={number}
          groupLabel={query.groupBy ? labels.field(query.groupBy, query.kind) : t('metric')}
          valueLabel={labels.metric(query)}
        />
      );
    case ChartType.CHART_TYPE_PIE:
      return <ValuePie series={ordered} number={number} />;
    default:
      return (
        <TimeChart
          type={type}
          series={ordered}
          stacked={isAdditive(query.metric)}
          number={number}
          resolution={resolution}
          bucketMillis={bucketMillisOf(resolution, data.interval)}
          onSelectRange={onSelectRange}
        />
      );
  }
});

type ValueProps = { series: DrawnSeries[]; number: (n: number) => string };

function Stat({ series, number }: ValueProps) {
  const value = series[0] ? soleValue(series[0]) : null;
  return (
    <div className="flex h-full items-center justify-center">
      <span className="text-4xl font-semibold tracking-tight">
        {value === null ? '—' : number(value)}
      </span>
    </div>
  );
}

function ValueTable({
  series,
  number,
  groupLabel,
  valueLabel,
}: ValueProps & { groupLabel: string; valueLabel: string }) {
  return (
    <div className="h-full overflow-y-auto">
      <Table className="table-fixed">
        <TableHeader>
          <TableRow>
            <TableHead>{groupLabel}</TableHead>
            <TableHead className="w-40 truncate text-right">{valueLabel}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {series.map((s) => {
            const value = soleValue(s);
            return (
              <TableRow key={s.id}>
                <TableCell className="truncate font-mono text-xs" title={s.label}>
                  {s.label}
                </TableCell>
                <TableCell className="text-right font-mono text-xs tabular-nums">
                  {value === null ? '—' : number(value)}
                </TableCell>
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
    </div>
  );
}

function ValuePie({ series, number }: ValueProps) {
  const animation = useFirstAnimation();
  const config = useMemo(() => seriesConfig(series), [series]);
  // No key: recharts spreads its data in props
  const data = series.map((s) => ({
    id: s.id,
    label: s.label,
    color: s.color,
    value: soleValue(s) ?? 0,
  }));
  const total = data.reduce((sum, d) => sum + d.value, 0);
  const shareOf = (value: number) => `${Math.round((value / (total || 1)) * 100)}%`;
  return (
    <ChartContainer config={config} className={FILL_CLASS}>
      <PieChart>
        <ChartTooltip
          content={
            <ChartTooltipContent
              hideLabel
              formatter={(value, _, item) => (
                <TooltipRow
                  color={item.payload?.color}
                  label={item.payload?.label}
                  value={`${number(Number(value))} (${shareOf(Number(value))})`}
                />
              )}
            />
          }
        />
        <Pie {...PIE} {...animation} data={data} dataKey="value" nameKey="id">
          {data.map((d) => (
            <Cell key={d.id} fill={d.color} />
          ))}
        </Pie>
        {data.length > 1 && (
          <ChartLegend content={<ChartLegendContent nameKey="id" className={LEGEND_CLASS} />} />
        )}
      </PieChart>
    </ChartContainer>
  );
}

interface TimeChartProps extends ValueProps {
  type: ChartType;
  /** The series add up: stacked */
  stacked: boolean;
  resolution: HistogramResolution;
  bucketMillis: number;
  onSelectRange?: (from: number, to: number) => void;
}

function TimeChart({
  type,
  series,
  stacked,
  number,
  resolution,
  bucketMillis,
  onSelectRange,
}: TimeChartProps) {
  const format = useFormatter();
  // The series picked in the legend, drawn alone; all of them when none
  const [focused, setFocused] = useState<string | null>(null);
  const focus = series.some((s) => s.id === focused) ? focused : null;
  const shown = focus ? series.filter((s) => s.id === focus) : series;
  const config = useMemo(() => seriesConfig(series), [series]);
  const data = useMemo(() => timeRows(series), [series]);
  const isBar = type === ChartType.CHART_TYPE_BAR;
  const drag = useRangeDrag({ data, bucketMillis, band: isBar, onSelectRange });
  const tickFormat = tickFormatOf(bucketMillis, resolution);
  const stackId = stacked ? 'all' : undefined;
  const labelOf = (_: unknown, payload: readonly { payload?: TimeRow }[]) => {
    const time = payload?.[0]?.payload?.time;
    return time ? format.dateTime(new Date(time), DATE_TIME_ZONE) : '';
  };

  const frame = (
    <>
      <CartesianGrid {...GRID} />
      <XAxis
        {...X_AXIS}
        tickFormatter={(time: number) => format.dateTime(new Date(time), tickFormat)}
      />
      <YAxis {...VALUE_AXIS} tickFormatter={number} />
      <ChartTooltip
        cursor={isBar ? BAR_CURSOR : undefined}
        content={<CompactTooltipContent config={config} labelFormatter={labelOf} format={number} />}
      />
      {series.length > 1 && (
        <ChartLegend
          content={
            <FocusLegend
              series={series}
              focused={focus}
              onFocus={(id) => setFocused((f) => (f === id ? null : id))}
            />
          }
        />
      )}
    </>
  );
  const props = { data, margin: CHART_MARGIN, ...drag.props };
  const dot = data.length <= DOTTED_POINTS;

  return (
    <ChartReveal kind={isBar ? 'bar' : 'line'} className="h-full w-full">
      <ChartContainer config={config} className={cn(FILL_CLASS, onSelectRange && 'select-none')}>
        {isBar ? (
          <BarChart {...props}>
            {frame}
            {shown.map((s, i) => (
              <Bar
                key={s.id}
                dataKey={s.id}
                stackId={stackId}
                fill={s.color}
                radius={barRadius(!stacked || i === shown.length - 1)}
                {...BAR}
                {...(stacked && shown.length > 1 ? STACK_GAP : undefined)}
              />
            ))}
            {drag.layer}
          </BarChart>
        ) : type === ChartType.CHART_TYPE_AREA ? (
          <AreaChart {...props}>
            {frame}
            {shown.map((s) => (
              <Area
                key={s.id}
                dataKey={s.id}
                stackId={stackId}
                stroke={s.color}
                fill={s.color}
                fillOpacity={areaOpacity(stacked)}
                dot={dot}
                {...AREA}
              />
            ))}
            {drag.layer}
          </AreaChart>
        ) : (
          <LineChart {...props}>
            {frame}
            {shown.map((s) => (
              <Line key={s.id} dataKey={s.id} stroke={s.color} dot={dot} {...LINE} />
            ))}
            {drag.layer}
          </LineChart>
        )}
      </ChartContainer>
    </ChartReveal>
  );
}

interface FocusLegendProps {
  series: DrawnSeries[];
  focused: string | null;
  onFocus: (id: string) => void;
}

/**
 * The legend of a chart over time: a click on a series draws it alone, on
 * its own scale, a second one draws them all again
 */
function FocusLegend({ series, focused, onFocus }: FocusLegendProps) {
  const t = useTranslations('Dashboard');
  return (
    <div className={cn('flex items-center justify-center pt-3', LEGEND_CLASS)}>
      {series.map((s) => (
        <button
          key={s.id}
          type="button"
          aria-pressed={focused === s.id}
          title={t(focused === s.id ? 'showAllSeries' : 'showSeriesAlone')}
          onMouseDown={(e) => e.stopPropagation()}
          onClick={() => onFocus(s.id)}
          className={cn(
            'flex max-w-48 cursor-pointer items-center gap-1.5 rounded-sm outline-none focus-visible:ring-2 focus-visible:ring-ring/50',
            focused && focused !== s.id && 'opacity-40',
          )}
        >
          <span className="size-2 shrink-0 rounded-[2px]" style={{ backgroundColor: s.color }} />
          <span className="truncate">{s.label}</span>
        </button>
      ))}
    </div>
  );
}

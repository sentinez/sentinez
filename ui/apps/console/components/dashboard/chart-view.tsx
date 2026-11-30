'use client';

import { memo, useMemo } from 'react';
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
import { CompactTooltipContent, TooltipRow } from '@/components/chart-tooltip';
import { DATE_TIME_ZONE, tickFormatOf } from '@/components/event-explorer/time-range';
import { bucketMillisOf } from '@/lib/api/analytic';
import { BAR_CURSOR, CHART_MARGIN, X_AXIS, Y_AXIS, seriesConfig } from '@/lib/chart';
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
}

/**
 * A chart of the series of a query, the size of its parent. Drawn again only
 * for another chart: a page draws many of them.
 */
export const ChartView = memo(function ChartView({ type, query, data, resolution }: Props) {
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

// The legend of the charts of several series, its names truncated
const LEGEND_CLASS = 'flex-wrap gap-x-4 gap-y-1 [&>div]:max-w-48 [&>div]:truncate';

function ValuePie({ series, number }: ValueProps) {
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
    <ChartContainer config={config} className="aspect-auto h-full w-full">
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
        <Pie
          data={data}
          dataKey="value"
          nameKey="id"
          innerRadius="55%"
          outerRadius="90%"
          stroke="var(--card)"
          strokeWidth={2}
          isAnimationActive={false}
        >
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
}

// A line shows no point on its own: the points of a short one are drawn
const DOTTED_POINTS = 2;

function TimeChart({ type, series, stacked, number, resolution, bucketMillis }: TimeChartProps) {
  const format = useFormatter();
  const config = useMemo(() => seriesConfig(series), [series]);
  const data = useMemo(() => timeRows(series), [series]);
  const tickFormat = tickFormatOf(bucketMillis, resolution);
  const stackId = stacked ? 'all' : undefined;
  const labelOf = (_: unknown, payload: readonly { payload?: TimeRow }[]) => {
    const time = payload?.[0]?.payload?.time;
    return time ? format.dateTime(new Date(time), DATE_TIME_ZONE) : '';
  };

  // Elements, not components: recharts finds its own children by their type
  const frame = [
    <CartesianGrid key="grid" vertical={false} />,
    <XAxis
      key="x"
      {...X_AXIS}
      tickFormatter={(time: number) => format.dateTime(new Date(time), tickFormat)}
    />,
    <YAxis key="y" {...Y_AXIS} width={56} allowDecimals tickFormatter={number} />,
    <ChartTooltip
      key="tooltip"
      cursor={type === ChartType.CHART_TYPE_BAR ? BAR_CURSOR : undefined}
      content={<CompactTooltipContent config={config} labelFormatter={labelOf} format={number} />}
    />,
    series.length > 1 && (
      <ChartLegend key="legend" content={<ChartLegendContent className={LEGEND_CLASS} />} />
    ),
  ];
  const props = { data, margin: CHART_MARGIN };
  const dot = data.length <= DOTTED_POINTS;

  return (
    <ChartContainer config={config} className="aspect-auto h-full w-full">
      {type === ChartType.CHART_TYPE_BAR ? (
        <BarChart {...props}>
          {frame}
          {series.map((s, i) => (
            <Bar
              key={s.id}
              dataKey={s.id}
              stackId={stackId}
              fill={s.color}
              stroke={stacked && series.length > 1 ? 'var(--card)' : undefined}
              strokeWidth={stacked && series.length > 1 ? 1 : 0}
              radius={!stacked || i === series.length - 1 ? [2, 2, 0, 0] : 0}
              isAnimationActive={false}
            />
          ))}
        </BarChart>
      ) : type === ChartType.CHART_TYPE_AREA ? (
        <AreaChart {...props}>
          {frame}
          {series.map((s) => (
            <Area
              key={s.id}
              dataKey={s.id}
              stackId={stackId}
              type="linear"
              stroke={s.color}
              strokeWidth={2}
              fill={s.color}
              fillOpacity={stacked ? 0.3 : 0.1}
              dot={dot}
              isAnimationActive={false}
            />
          ))}
        </AreaChart>
      ) : (
        <LineChart {...props}>
          {frame}
          {series.map((s) => (
            <Line
              key={s.id}
              dataKey={s.id}
              type="linear"
              stroke={s.color}
              strokeWidth={2}
              dot={dot}
              isAnimationActive={false}
            />
          ))}
        </LineChart>
      )}
    </ChartContainer>
  );
}

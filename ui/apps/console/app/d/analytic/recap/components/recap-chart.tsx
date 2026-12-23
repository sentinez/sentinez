'use client';

import { useMemo } from 'react';
import { useTranslations } from 'next-intl';
import { Bar, CartesianGrid, ComposedChart, Line, XAxis, YAxis } from 'recharts';

import {
  ChartContainer,
  ChartLegend,
  ChartLegendContent,
  ChartTooltip,
} from '@sentinez/ui/components/chart';
import { ChartReveal } from '@/components/chart-reveal';
import { CompactTooltipContent } from '@/components/chart-tooltip';
import {
  BAR,
  BAR_CURSOR,
  CHART_COLORS,
  CHART_MARGIN,
  GRID,
  LEGEND_CLASS,
  LINE,
  OTHER_COLOR,
  RESOURCE_CHART,
  VALUE_AXIS,
  X_AXIS,
  barRadius,
  seriesConfig,
} from '@/lib/chart';
import { Sparkline } from '@/components/sparkline';
import { compactNumber } from '@/lib/number';

/** The value of a day, a weekday or a month */
export interface RecapPoint {
  time: Date | undefined;
  value: number;
  /** That of the same day of the month before */
  previous?: number;
}

const rowsOf = (points: RecapPoint[]) =>
  points.map((p) => ({ ...p, time: p.time?.getTime() ?? 0 }));

interface ChartProps {
  points: RecapPoint[];
  /** What the values are; the requests by default */
  label?: string;
  labelOf: (time: Date) => string;
  format?: (value: number) => string;
}

/** A number of a recap over time: a bar per point, under the line of the month before */
export function RecapChart({ points, label, labelOf, format = compactNumber }: ChartProps) {
  const t = useTranslations('Recap');
  const name = label ?? t('requests');
  const compared = points.some((p) => p.previous !== undefined);
  const config = useMemo(
    () =>
      seriesConfig([
        { id: 'value', label: name, color: CHART_COLORS[3] },
        ...(compared ? [{ id: 'previous', label: t('monthBefore'), color: OTHER_COLOR }] : []),
      ]),
    [t, name, compared],
  );
  const rows = useMemo(() => rowsOf(points), [points]);

  return (
    <ChartReveal kind="bar">
      <ChartContainer config={config} className={RESOURCE_CHART.className}>
        <ComposedChart data={rows} margin={CHART_MARGIN}>
          <CartesianGrid {...GRID} />
          <XAxis {...X_AXIS} tickFormatter={(time: number) => labelOf(new Date(time))} />
          <YAxis {...VALUE_AXIS} tickFormatter={format} />
          <ChartTooltip
            cursor={BAR_CURSOR}
            content={
              <CompactTooltipContent
                config={config}
                format={format}
                labelFormatter={(_, payload) => {
                  const time = payload?.[0]?.payload?.time;
                  return typeof time === 'number' ? labelOf(new Date(time)) : '';
                }}
              />
            }
          />
          <Bar {...BAR} dataKey="value" fill="var(--color-value)" radius={barRadius(true)} />
          {compared && (
            <Line {...LINE} dataKey="previous" stroke="var(--color-previous)" dot={false} />
          )}
          {compared && <ChartLegend content={<ChartLegendContent className={LEGEND_CLASS} />} />}
        </ComposedChart>
      </ChartContainer>
    </ChartReveal>
  );
}

const SPARKLINE_CONFIG = seriesConfig([{ id: 'value', label: '', color: CHART_COLORS[3] }]);

/** The shape of the requests of a recap on its card: no tooltip, the card is a link */
export function RecapSparkline({ points }: { points: RecapPoint[] }) {
  return <Sparkline data={points} dataKey="value" config={SPARKLINE_CONFIG} />;
}

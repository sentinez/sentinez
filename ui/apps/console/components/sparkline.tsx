'use client';

import type { ReactElement } from 'react';
import { useFormatter } from 'next-intl';
import { Line, LineChart } from 'recharts';

import { type ChartConfig, ChartContainer, ChartTooltip } from '@sentinez/ui/components/chart';
import { cn } from '@sentinez/ui/lib/utils';
import { ChartReveal } from '@/components/chart-reveal';
import { SPARKLINE, TOOLTIP } from '@/lib/chart';
import { compactNumber } from '@/lib/number';

// The start of a bucket, as "14:00"
export const HOUR_FORMAT = { hour: '2-digit', minute: '2-digit' } as const;

/**
 * The tooltip of a sparkline, on one line: the hour of the bucket (the buckets
 * are the last 24 hours, the hour is enough) and its value, of `dataKey`
 */
export function SparklineTooltip({
  active,
  payload,
  dataKey,
  label,
}: {
  dataKey: string;
  /** What the value is */
  label: string;
  /** Set by the chart */
  active?: boolean;
  payload?: readonly { payload?: { time: number } & Record<string, number> }[];
}) {
  const format = useFormatter();
  const bucket = payload?.[0]?.payload;
  if (!active || !bucket) return null;
  return (
    <div
      className={SPARKLINE.tooltipClassName}
      style={{ width: SPARKLINE.tooltipWidth }}
      aria-label={label}
    >
      <span className="text-muted-foreground">
        {format.dateTime(new Date(bucket.time), HOUR_FORMAT)}
      </span>
      <span className="truncate font-mono font-medium tabular-nums">
        {compactNumber(bucket[dataKey] ?? 0)}
      </span>
    </div>
  );
}

interface Props<T extends object> {
  data: T[];
  dataKey: keyof T & string;
  /** Holds the color of dataKey */
  config: ChartConfig;
  /** The content of the tooltip */
  tooltip: ReactElement;
  /** Another height than the one of a card */
  className?: string;
}

/** The line of a card (SPARKLINE): no axes */
export function Sparkline<T extends object>({
  data,
  dataKey,
  config,
  tooltip,
  className,
}: Props<T>) {
  return (
    <ChartReveal className="w-full">
      <ChartContainer
        config={config}
        className={cn(SPARKLINE.className, className)}
        initialDimension={SPARKLINE.initialDimension}
      >
        <LineChart data={data} margin={SPARKLINE.margin}>
          <ChartTooltip {...TOOLTIP} {...SPARKLINE.tooltip} cursor={false} content={tooltip} />
          <Line
            dataKey={dataKey}
            type={SPARKLINE.curve}
            stroke={`var(--color-${dataKey})`}
            strokeWidth={SPARKLINE.strokeWidth}
            activeDot={SPARKLINE.activeDot}
            dot={false}
            isAnimationActive={false}
          />
        </LineChart>
      </ChartContainer>
    </ChartReveal>
  );
}

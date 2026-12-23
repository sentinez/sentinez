'use client';

import type { ReactElement } from 'react';
import { Line, LineChart } from 'recharts';

import { type ChartConfig, ChartContainer, ChartTooltip } from '@sentinez/ui/components/chart';
import { cn } from '@sentinez/ui/lib/utils';
import { ChartReveal } from '@/components/chart-reveal';
import { SPARKLINE } from '@/lib/chart';

interface Props<T extends object> {
  data: T[];
  dataKey: keyof T & string;
  /** Holds the color of dataKey */
  config: ChartConfig;
  /** The content of the tooltip; without it the chart is a mere shape, hidden from readers */
  tooltip?: ReactElement;
}

/** The line of a card (SPARKLINE): no axes */
export function Sparkline<T extends object>({ data, dataKey, config, tooltip }: Props<T>) {
  return (
    <ChartReveal className={cn('w-full', !tooltip && 'pointer-events-none')}>
      <ChartContainer
        config={config}
        className={SPARKLINE.className}
        initialDimension={SPARKLINE.initialDimension}
        aria-hidden={!tooltip}
      >
        <LineChart data={data} margin={SPARKLINE.margin}>
          {tooltip && <ChartTooltip {...SPARKLINE.tooltip} cursor={false} content={tooltip} />}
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

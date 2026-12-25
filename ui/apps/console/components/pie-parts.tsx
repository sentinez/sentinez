'use client';

import { type ReactNode, useMemo } from 'react';
import { Cell, Pie, PieChart } from 'recharts';

import { ChartContainer, ChartTooltip } from '@sentinez/ui/components/chart';
import { valueTooltip } from '@/components/chart-tooltip';
import { useFirstAnimation } from '@/hooks/use-first-animation';
import { type ChartSeries, FILL_CLASS, PIE, seriesConfig, TOOLTIP } from '@/lib/chart';

/** A part of a total */
export interface PiePart extends ChartSeries {
  value: number;
}

interface Props {
  parts: PiePart[];
  /** A value as the tooltip tells it */
  valueOf: (value: number) => string;
  /** The legend, if any */
  children?: ReactNode;
}

/** What a total is made of: a donut as large as its parent */
export function PieParts({ parts, valueOf, children }: Props) {
  const animation = useFirstAnimation();
  const config = useMemo(() => seriesConfig(parts), [parts]);

  return (
    <ChartContainer config={config} className={FILL_CLASS}>
      <PieChart>
        <ChartTooltip {...TOOLTIP} content={valueTooltip(valueOf)} />
        <Pie {...PIE} {...animation} data={parts} dataKey="value" nameKey="id">
          {parts.map((p) => (
            <Cell key={p.id} fill={p.color} />
          ))}
        </Pie>
        {children}
      </PieChart>
    </ChartContainer>
  );
}

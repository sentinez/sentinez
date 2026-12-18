import type { ComponentProps, CSSProperties, ReactNode } from 'react';
import { type ChartConfig, ChartTooltipContent } from '@sentinez/ui/components/chart';
import { compactNumber } from '@/lib/number';

type Indicator = 'line' | 'dot';

// TooltipRow the row of a series in a tooltip, as the default ones: its
// indicator, label and value
export function TooltipRow({
  color,
  label,
  value,
  indicator = 'dot',
}: {
  color?: string;
  label: ReactNode;
  value: string;
  indicator?: Indicator;
}) {
  return (
    <>
      <div
        className={
          indicator === 'dot'
            ? 'h-2.5 w-2.5 shrink-0 rounded-[2px] bg-(--color-bg)'
            : 'w-1 shrink-0 rounded-[2px] bg-(--color-bg)'
        }
        style={{ '--color-bg': color } as CSSProperties}
      />
      <div className="flex min-w-0 flex-1 items-center justify-between gap-2 leading-none">
        <span className="max-w-56 truncate text-muted-foreground">{label}</span>
        <span className="font-mono font-medium text-foreground tabular-nums">{value}</span>
      </div>
    </>
  );
}

// CompactTooltipContent a ChartTooltipContent with its values formatted,
// compact by default (1.2K, 3.4M): ChartTooltipContent only formats a value
// by replacing the whole row
export function CompactTooltipContent({
  config,
  indicator = 'dot',
  format = compactNumber,
  ...props
}: Omit<ComponentProps<typeof ChartTooltipContent>, 'indicator' | 'formatter'> & {
  config: ChartConfig;
  indicator?: Indicator;
  format?: (value: number) => string;
}) {
  return (
    <ChartTooltipContent
      {...props}
      indicator={indicator}
      formatter={(value, name, item) => (
        <TooltipRow
          color={item.payload?.fill ?? item.color}
          label={config[String(item.dataKey ?? name)]?.label ?? name}
          value={typeof value === 'number' ? format(value) : String(value)}
          indicator={indicator}
        />
      )}
    />
  );
}

/**
 * The tooltip of a chart of one value per group (a pie, horizontal bars): the
 * group of the item, its color and its value told
 */
export function valueTooltip(valueOf: (value: number) => string) {
  return (
    <ChartTooltipContent
      hideLabel
      formatter={(value, _, item) => (
        <TooltipRow
          color={item.payload?.color}
          label={item.payload?.label}
          value={valueOf(Number(value))}
        />
      )}
    />
  );
}

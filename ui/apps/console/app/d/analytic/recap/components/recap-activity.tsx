'use client';

import { useTranslations } from 'next-intl';

import { cn } from '@sentinez/ui/lib/utils';
import { DAY_MILLIS } from '@/lib/api/analytic/common';
import { ACTIVITY } from '@/lib/chart';
import { activityLevels, monthStart, weekdayOf } from '@/lib/recap';
import type { RecapPoint } from './recap-chart';
import { usePeriodLabel } from './use-period-label';

const { labelHeight, legendCell } = ACTIVITY;
// The most weeks a month spans: the graphs of all months are as tall
const MONTH_WEEKS = 6;

interface Props {
  /** The value of each day; a day without one is drawn empty */
  points: RecapPoint[];
  year: number;
  /**
   * From 0: a calendar of the month, a row per week under the names of the
   * weekdays. Without it the year, as Git hosts draw it: a column per week under
   * the names of the months.
   */
  month?: number;
}

/**
 * A square per day of a period, weeks from Monday, darker the more requests
 * the day had next to the others. No tooltip: the card is a link.
 */
export function RecapActivity({ points, year, month }: Props) {
  const t = useTranslations('Recap');
  const label = usePeriodLabel();
  const levelOf = activityLevels(points);

  const calendar = month !== undefined;
  const { cell, step } = ACTIVITY[calendar ? 'month' : 'year'];
  const start = monthStart(year, month ?? 0);
  const end = monthStart(year, calendar ? month + 1 : 12);
  const from = start.getTime();
  const offset = weekdayOf(start);
  const days = Array.from({ length: (end.getTime() - from) / DAY_MILLIS }, (_, i) => {
    const week = Math.floor((i + offset) / 7);
    const weekday = (i + offset) % 7;
    const [column, row] = calendar ? [weekday, week] : [week, weekday];
    return { time: from + i * DAY_MILLIS, column, row };
  });
  // Named: the days of the first whole week of a month, the first of each month
  const nameOf = calendar ? label.narrowWeekday : label.shortMonth;
  const named = days.filter((d) =>
    calendar ? d.row === (offset > 0 ? 1 : 0) : new Date(d.time).getUTCDate() === 1,
  );
  const columns = calendar ? 7 : Math.ceil((days.length + offset) / 7);
  const rows = calendar ? MONTH_WEEKS : 7;
  const width = columns * step - (step - cell);
  const height = labelHeight + rows * step - (step - cell);

  return (
    <div
      aria-hidden
      className="pointer-events-none flex flex-wrap items-end justify-between gap-x-4 gap-y-2"
    >
      <svg
        width={width}
        height={height}
        viewBox={`0 0 ${width} ${height}`}
        className="h-auto max-w-full"
      >
        {named.map((d) => (
          <text
            key={d.time}
            x={d.column * step + (calendar ? cell / 2 : 0)}
            y={10}
            textAnchor={calendar ? 'middle' : 'start'}
            // shrunk with the graph of a year, they could not be read
            className={cn(ACTIVITY.labelClassName, !calendar && 'max-sm:hidden')}
          >
            {nameOf(new Date(d.time))}
          </text>
        ))}
        {days.map((d) => (
          <rect
            key={d.time}
            x={d.column * step}
            y={labelHeight + d.row * step}
            width={cell}
            height={cell}
            rx={ACTIVITY.radius}
            {...ACTIVITY.levels[levelOf(d.time)]}
          />
        ))}
      </svg>
      <div className="flex items-center gap-1 text-xs text-muted-foreground">
        {t('less')}
        {ACTIVITY.levels.map((level, i) => (
          <svg key={i} width={legendCell} height={legendCell}>
            <rect width={legendCell} height={legendCell} rx={ACTIVITY.radius} {...level} />
          </svg>
        ))}
        {t('more')}
      </div>
    </div>
  );
}

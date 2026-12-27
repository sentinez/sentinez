'use client';

import type { ReactNode } from 'react';

import { TimeRangePicker } from '@/components/event-explorer/time-range-picker';
import { RefreshButton } from '@/components/refresh-button';
import type { TimeRange } from '@/lib/time-range';

interface Props {
  range: TimeRange;
  pickRange: (range: TimeRange) => void;
  refresh: () => void;
  loading?: boolean;
  /** Other controls, before the time range */
  children?: ReactNode;
}

/** The time range of a page and its refresh, in its PageLayoutHeader */
export function RangeControls({ range, pickRange, refresh, loading, children }: Props) {
  return (
    <div className="flex min-w-0 max-w-full items-center gap-2">
      {children}
      <TimeRangePicker value={range} onChange={pickRange} />
      <RefreshButton loading={loading} onRefresh={refresh} />
    </div>
  );
}

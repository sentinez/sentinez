'use client';

import { useMemo } from 'react';
import { type DateTimeFormatOptions, useFormatter } from 'next-intl';

/** The names of the periods of the recaps, in UTC as they are cut */
export function usePeriodLabel() {
  const format = useFormatter();
  return useMemo(() => {
    const of = (options: DateTimeFormatOptions) => (date: Date | undefined) =>
      date ? format.dateTime(date, { ...options, timeZone: 'UTC' }) : '';
    return {
      /** "November" */
      month: of({ month: 'long' }),
      /** "Nov" */
      shortMonth: of({ month: 'short' }),
      /** "November 2026" */
      monthYear: of({ month: 'long', year: 'numeric' }),
      /** "Nov 5" */
      day: of({ month: 'short', day: 'numeric' }),
      /** "Mon" */
      weekday: of({ weekday: 'short' }),
      /** "M" */
      narrowWeekday: of({ weekday: 'narrow' }),
      /** "Dec 1, 2026" */
      date: of({ dateStyle: 'medium' }),
    };
  }, [format]);
}

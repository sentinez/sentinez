'use client';

import { useState, type ReactNode } from 'react';

import { cn } from '@sentinez/ui/lib/utils';
import { useCovered } from '@/components/tab-loading';
import { PLACEHOLDER } from '@/lib/chart';

interface Props {
  /** The chart; none while it first loads */
  children?: ReactNode;
  className?: string;
}

/**
 * The box of a chart and, until it has one, its placeholder: still, not
 * pulsing, and faded out over the chart drawn under it, so that the chart does
 * not blink as its placeholder goes. A chart that came under the cover of a
 * tab switch has none: the placeholder would flash as the cover lifts.
 */
export function ChartFrame({ children, className }: Props) {
  const covered = useCovered();
  // The placeholder is seen: only then it fades out
  const [waited, setWaited] = useState(false);
  if (!children && !covered && !waited) setWaited(true);

  return (
    <div className={cn('relative w-full', className)}>
      {children}
      {(waited || !children) && (
        <div
          aria-hidden
          className={cn(PLACEHOLDER.className, children && PLACEHOLDER.fading)}
          onTransitionEnd={() => setWaited(false)}
        />
      )}
    </div>
  );
}

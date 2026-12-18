'use client';

import { useRef, useState, type ReactNode } from 'react';

import { cn } from '@sentinez/ui/lib/utils';
import { useCovered } from '@/components/tab-loading';
import { useElementWidth } from '@/hooks/use-element-width';
import { RESIZE_SETTLE_MILLIS } from '@/lib/delays';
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
 * tab switch has none: the placeholder would flash as the cover lifts. The
 * chart is drawn to the size of the box once it stops resizing.
 */
export function ChartFrame({ children, className }: Props) {
  const covered = useCovered();
  const box = useRef<HTMLDivElement>(null);
  // The chart keeps its width while its box resizes and is drawn once to the
  // new one (RESIZE_SETTLE_MILLIS), not at each frame of a transition; clipped
  // meanwhile when the box is narrower
  const width = useElementWidth(box, RESIZE_SETTLE_MILLIS);
  // The placeholder is seen: only then it fades out
  const [waited, setWaited] = useState(false);
  if (!children && !covered && !waited) setWaited(true);

  return (
    <div ref={box} className={cn('relative w-full overflow-x-clip', className)}>
      <div className="h-full" style={width > 0 ? { width } : undefined}>
        {children}
      </div>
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

'use client';

import { useCallback, useEffect, useRef, useState } from 'react';

import { PIE_ANIMATION } from '@/lib/chart';

/**
 * The props that keep recharts animating a chart (PIE_ANIMATION) only when it is
 * first drawn. That is over a while after the last start, not at
 * onAnimationEnd: recharts calls it too when the layout (a legend measured)
 * restarts the animation.
 */
export function useFirstAnimation() {
  const [over, setOver] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => () => clearTimeout(timer.current), []);
  // stable: a new callback would restart the animation
  const onAnimationStart = useCallback(() => {
    clearTimeout(timer.current);
    timer.current = setTimeout(() => setOver(true), PIE_ANIMATION.animationDuration);
  }, []);
  // 'auto': not for who prefers reduced motion
  return { isAnimationActive: over ? false : ('auto' as const), onAnimationStart };
}

'use client';

import { useCallback, useState } from 'react';
import { useReducedMotion } from 'motion/react';
import { Line, type LineProps } from 'recharts';

import { ANIMATION } from '@/lib/chart';

type Props = Omit<LineProps, 'ref' | 'isAnimationActive' | 'onAnimationStart' | 'strokeOpacity'> & {
  /** False: drawn whole at once */
  isAnimationActive?: boolean;
};

/**
 * A line that draws itself left to right. It is hidden until its animation
 * starts: on the first render its path is not measured yet, and recharts
 * would draw it whole for a frame (a dasharray of zeros is a solid stroke)
 * before growing it from nothing.
 */
export function AnimatedLine({ isAnimationActive = true, ...props }: Props) {
  // Not 'auto': recharts then dashes a line it does not animate with the
  // length of its previous path
  const active = !useReducedMotion() && isAnimationActive;
  const [started, setStarted] = useState(false);
  // stable: a new callback would restart the animation on every render
  const onAnimationStart = useCallback(() => setStarted(true), []);
  return (
    <Line
      {...props}
      {...ANIMATION}
      isAnimationActive={active}
      strokeOpacity={started || !active ? 1 : 0}
      onAnimationStart={onAnimationStart}
    />
  );
}

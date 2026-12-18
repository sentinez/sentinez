'use client';

import { useEffect, useState, type RefObject } from 'react';

/**
 * The content width of the element of ref, 0 until measured or without a ref;
 * follows its resizes, at once or, given `settleMillis`, once it has kept a
 * size for them (its first size at once): a transition sets it once, at its
 * end.
 */
export function useElementWidth(
  ref: RefObject<HTMLElement | null> | null,
  settleMillis = 0,
): number {
  const [width, setWidth] = useState(0);

  useEffect(() => {
    const element = ref?.current;
    if (!element) return;
    let measured = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const observer = new ResizeObserver(([entry]) => {
      const next = entry?.contentRect.width ?? 0;
      clearTimeout(timer);
      if (settleMillis === 0 || !measured) {
        measured = next > 0;
        setWidth(next);
        return;
      }
      timer = setTimeout(() => setWidth(next), settleMillis);
    });
    observer.observe(element);
    return () => {
      observer.disconnect();
      clearTimeout(timer);
    };
  }, [ref, settleMillis]);

  return width;
}

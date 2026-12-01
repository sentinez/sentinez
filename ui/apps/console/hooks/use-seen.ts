'use client';

import { useEffect, useState, type RefObject } from 'react';

/**
 * Whether the element was ever in the viewport, as `options` (a constant)
 * count it; not looked at while `enabled` is false
 */
export function useSeen(
  ref: RefObject<Element | null>,
  options: IntersectionObserverInit,
  enabled = true,
): boolean {
  const [seen, setSeen] = useState(false);
  useEffect(() => {
    const element = ref.current;
    if (seen || !enabled || !element) return;
    const observer = new IntersectionObserver(([entry]) => {
      if (entry?.isIntersecting) setSeen(true);
    }, options);
    observer.observe(element);
    return () => observer.disconnect();
  }, [ref, options, enabled, seen]);
  return seen;
}

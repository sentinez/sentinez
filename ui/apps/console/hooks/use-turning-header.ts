'use client';

import { useEffect, type RefObject } from 'react';

// How far (px) the page scrolls the other way before it counts as a turn: more
// than a finger trembles on a trackpad
const TURN = 10;
// The transition of a turn, --turn in custom.css, and a frame or two
const TURN_MILLIS = 300;
const HIDDEN = 'data-header-hidden';

/**
 * Hides the header of a page (head, in a .page-layout) as the page scrolls
 * down, and brings it back as it scrolls up, wherever the page is. Only
 * attributes and a variable are set, on the .page-layout, the rest is in
 * custom.css: nothing renders as the page scrolls.
 */
export function useTurningHeader(head: RefObject<HTMLElement | null>) {
  useEffect(() => {
    const top = head.current;
    const page = top?.closest<HTMLElement>('.page-layout');
    if (!page || !top) return;

    // Where the page last turned: a turn counts past TURN
    let turn = window.scrollY;
    // The furthest the page scrolls
    let end = Infinity;
    let height = 0;
    let turning: ReturnType<typeof setTimeout> | undefined;
    // Hides the header or brings it back, moving to it (data-turning)
    const hide = (on: boolean) => {
      if (page.hasAttribute(HIDDEN) === on) return;
      page.toggleAttribute('data-turning', true);
      page.toggleAttribute(HIDDEN, on);
      clearTimeout(turning);
      turning = setTimeout(() => page.removeAttribute('data-turning'), TURN_MILLIS);
    };
    const update = () => {
      // Within the page: a bounce at its ends is not a turn
      const y = Math.max(0, Math.min(window.scrollY, end));
      const hidden = page.hasAttribute(HIDDEN);
      if (hidden ? y > turn : y < turn) turn = y;
      else if (Math.abs(y - turn) > TURN) {
        hide(!hidden);
        turn = y;
      }
    };
    // After a layout, never as the page scrolls: it reads the layout
    const measure = () => {
      end = document.documentElement.scrollHeight - window.innerHeight;
      // Written when it changes only: all that is in the page inherits it
      if (height === top.offsetHeight) return;
      height = top.offsetHeight;
      page.style.setProperty('--header-height', `${height}px`);
    };
    // The keyboard reaches the controls of a hidden header
    const show = () => {
      hide(false);
      turn = window.scrollY;
      update();
    };
    update();
    // The header wraps on a phone: the page is taller
    const observer = new ResizeObserver(measure);
    observer.observe(page);
    top.addEventListener('focusin', show);
    window.addEventListener('scroll', update, { passive: true });
    window.addEventListener('resize', measure);
    return () => {
      clearTimeout(turning);
      observer.disconnect();
      top.removeEventListener('focusin', show);
      window.removeEventListener('scroll', update);
      window.removeEventListener('resize', measure);
      // The page may outlive its header
      page.removeAttribute(HIDDEN);
      page.removeAttribute('data-turning');
    };
  }, [head]);
}

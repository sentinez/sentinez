'use client';

import { useRef, useState, type ReactNode } from 'react';
import Link from 'next/link';
import {
  motion,
  useMotionValueEvent,
  useReducedMotion,
  useScroll,
  useTransform,
} from 'motion/react';

import { SentinezLogo } from '@sentinez/ui/core/sentinez-logo';

import { filmLevels } from '@/components/prologue/film-sound';
import { homeHref, type Lang } from '@/lib/lang';

// How far to scroll until the mark is alone
const SCROLL_PX = 240;
// The sides of the mark, at the top of the page and alone, and its gap to the name
const MARK_PX = 24;
const MARK_ALONE_PX = 44;
const GAP_PX = 6;

/**
 * The mark and SENTINÉZ in Phudu, a link to the home page. On scroll the name
 * shrinks into the mark and fades out, as the mark grows; the children, after
 * the name, stay and end up beside the mark. The name gives up its room on the
 * way, so a parent that centers the link keeps what is left centered. The mark
 * turns into music bars while the film plays aloud. With reduced motion all stay
 * as they are at the top.
 */
export function BrandLink({ lang, children }: { lang: Lang; children?: ReactNode }) {
  const markRef = useRef<HTMLSpanElement>(null);
  const nameRef = useRef<HTMLSpanElement>(null);
  const [sounding, setSounding] = useState(false);
  const reducedMotion = useReducedMotion();
  const { scrollY } = useScroll();

  // 0 at the top of the page, 1 with the mark alone
  const progress = useTransform(scrollY, (y) =>
    reducedMotion ? 0 : Math.min(1, Math.max(0, y) / SCROLL_PX),
  );
  const markSize = useTransform(progress, [0, 1], [MARK_PX, MARK_ALONE_PX]);
  const nameScale = useTransform(progress, [0, 1], [1, 0]);
  // gone a little before it is too small to read
  const nameOpacity = useTransform(progress, [0, 0.8], [1, 0]);
  // a scaled box keeps its width: take back what the name no longer fills
  const nameMargin = useTransform(
    progress,
    (p) => -p * ((nameRef.current?.offsetWidth ?? 0) + GAP_PX),
  );

  // at every frame: straight to the style, React only hears of start and stop
  useMotionValueEvent(filmLevels, 'change', (levels) => {
    setSounding(levels !== null);
    levels?.forEach((level, i) => {
      markRef.current?.style.setProperty(`--sz-level-${i}`, level.toFixed(3));
    });
  });

  return (
    <Link
      href={homeHref(lang)}
      className="sz-logo-trigger flex items-center text-(--brand)"
      style={{ gap: GAP_PX }}
    >
      <motion.span ref={markRef} style={{ width: markSize, height: markSize }} className="shrink-0">
        <SentinezLogo
          full
          fill="currentColor"
          label=""
          animate={sounding ? 'level' : 'hover'}
          className="size-full"
        />
      </motion.span>
      <motion.span
        ref={nameRef}
        style={{ scale: nameScale, opacity: nameOpacity, marginRight: nameMargin }}
        className="origin-left font-['Phudu',sans-serif] text-xl font-bold whitespace-nowrap"
      >
        SENTINÉZ
      </motion.span>
      {children}
    </Link>
  );
}

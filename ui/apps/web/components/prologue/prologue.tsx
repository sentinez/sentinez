'use client';

import { useEffect, useRef, useState } from 'react';
import { Pause, Play, Volume2, VolumeX } from 'lucide-react';
import { motion, useReducedMotion, useScroll, useTransform } from 'motion/react';

import { useHlsVideo } from '@sentinez/ui/hooks/use-hls-video';
import { listenTo, type FilmSound } from '@/components/prologue/film-sound';
import type { Lang } from '@/lib/lang';

// The HLS files are static: a CDN can serve them from its own origin. A new
// cut of the film goes to a new version folder, as these are cached for good.
const BASE = `${process.env.NEXT_PUBLIC_CDN_URL ?? ''}/videos/prologue/v1`;

// The height of the bar that stays above the film (SiteHeader, h-20)
const HEADER_PX = 80;

// A short buffer: who leaves early has not paid for the whole film
const PLAYER = { maxBufferLength: 8, maxMaxBufferLength: 8 };

const BUTTON =
  'flex size-10 cursor-pointer items-center justify-center rounded-lg bg-black/70 text-white transition-colors hover:bg-black focus-visible:outline-2 focus-visible:outline-white';

const TEXT = {
  en: {
    film: 'How we got here: the story of Sentinéz',
    soundOn: 'Turn sound on',
    soundOff: 'Turn sound off',
    play: 'Play video',
    pause: 'Pause video',
  },
  vi: {
    film: 'Vì sao có ngày hôm nay: câu chuyện của Sentinéz',
    soundOn: 'Bật tiếng',
    soundOff: 'Tắt tiếng',
    play: 'Phát video',
    pause: 'Tạm dừng video',
  },
} satisfies Record<Lang, object>;

/**
 * The prologue film, in the language of the page, muted until the viewer turns
 * the sound on, as browsers only autoplay a muted video: it plays while in
 * view, until the viewer pauses it or it ends, and widens on scroll from the
 * page's margins (`--page-margin`) to its edges. With reduced motion only the
 * button starts it. The player and the video load on the first play. With the
 * sound on, the mark of the header moves to it (`filmLevels`).
 */
export function Prologue({ lang }: { lang: Lang }) {
  const t = TEXT[lang];
  const frameRef = useRef<HTMLDivElement>(null);
  const soundRef = useRef<FilmSound | null>(null);
  const [muted, setMuted] = useState(true);
  const reducedMotion = useReducedMotion();
  const { videoRef, hlsRef, playing, toggle, hold, videoProps } = useHlsVideo(
    `${BASE}/${lang}/master.m3u8`,
    PLAYER,
  );

  // from the top of the page until the film reaches the bar of the page
  const { scrollY } = useScroll();
  const grow = useTransform(scrollY, (y) => {
    if (reducedMotion) return 1;
    const distance = (frameRef.current?.offsetTop ?? 0) - HEADER_PX;
    return Math.min(1, Math.max(0, y) / Math.max(1, distance));
  });
  const clipPath = useTransform(
    grow,
    (g) => `inset(0 calc(var(--page-margin) * ${1 - g}) round ${4 * (1 - g)}px)`,
  );
  const buttonShift = useTransform(grow, (g) => `translateX(calc(var(--page-margin) * ${g - 1}))`);

  useEffect(
    () => () => {
      soundRef.current?.close();
      soundRef.current = null;
    },
    [],
  );

  useEffect(() => {
    const video = videoRef.current;
    // no hls.js, no levels: the browser may play another origin by itself, and
    // listening to that would silence it
    if (!video || !hlsRef.current || !playing || muted || reducedMotion) return;
    soundRef.current ??= listenTo(video);
    return soundRef.current.follow();
  }, [videoRef, hlsRef, playing, muted, reducedMotion]);

  return (
    <div ref={frameRef} className="relative mb-16 md:mb-24">
      {/* a wide window crops the film's own black bars, never its picture */}
      <motion.div
        style={{ clipPath }}
        className="h-[max(min(90svh,56.25vw),41.8vw)] w-full bg-black"
      >
        <video
          {...videoProps}
          aria-label={t.film}
          className="size-full object-cover"
          poster={`${BASE}/poster.webp`}
          muted={muted}
          // scrolling back does not restart it
          onEnded={hold}
        />
      </motion.div>
      <motion.div
        style={{ transform: buttonShift }}
        className="absolute right-4 bottom-4 flex gap-2"
      >
        <button
          type="button"
          aria-label={muted ? t.soundOn : t.soundOff}
          onClick={() => setMuted(!muted)}
          className={BUTTON}
        >
          {muted ? <VolumeX className="size-4" /> : <Volume2 className="size-4" />}
        </button>
        <button
          type="button"
          aria-label={playing ? t.pause : t.play}
          onClick={toggle}
          className={BUTTON}
        >
          {playing ? <Pause className="size-4" /> : <Play className="size-4" />}
        </button>
      </motion.div>
    </div>
  );
}

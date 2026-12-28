'use client';

import { useEffect, useRef, useState } from 'react';
import type Hls from 'hls.js';
import { Pause, Play, Volume2, VolumeX } from 'lucide-react';
import { motion, useReducedMotion, useScroll, useTransform } from 'motion/react';

import { listenTo, type FilmSound } from '@/components/prologue/film-sound';
import type { Lang } from '@/lib/lang';

// The HLS files are static: a CDN can serve them from its own origin. A new
// cut of the film goes to a new version folder, as these are cached for good.
const BASE = `${process.env.NEXT_PUBLIC_CDN_URL ?? ''}/videos/prologue/v1`;

// The height of the bar that stays above the film (SiteHeader, h-20)
const HEADER_PX = 80;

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
  const videoRef = useRef<HTMLVideoElement>(null);
  const hlsRef = useRef<Hls | null>(null);
  const loadedRef = useRef(false);
  const soundRef = useRef<FilmSound | null>(null);
  // the viewer stopped it, or it ended: scrolling back does not restart it
  const heldRef = useRef(false);
  const [playing, setPlaying] = useState(false);
  const [muted, setMuted] = useState(true);
  const reducedMotion = useReducedMotion();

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

  const unload = () => {
    hlsRef.current?.destroy();
    hlsRef.current = null;
    loadedRef.current = false;
  };

  // back to the poster; the button tries again
  const reset = () => {
    unload();
    heldRef.current = true;
    setPlaying(false);
  };

  const load = async (video: HTMLVideoElement) => {
    loadedRef.current = true;
    const src = `${BASE}/${lang}/master.m3u8`;
    const { default: HlsPlayer } = await import('hls.js/light');
    // unmounted meanwhile
    if (!video.isConnected) return;
    if (!HlsPlayer.isSupported()) {
      // iOS Safari plays HLS by itself
      video.src = src;
      return;
    }
    // a short buffer: who leaves early has not paid for the whole film
    const hls = new HlsPlayer({
      capLevelToPlayerSize: true,
      maxBufferLength: 8,
      maxMaxBufferLength: 8,
    });
    hls.on(HlsPlayer.Events.ERROR, (_, data) => {
      if (data.fatal) reset();
    });
    hls.loadSource(src);
    hls.attachMedia(video);
    hlsRef.current = hls;
  };

  const play = async () => {
    const video = videoRef.current;
    if (!video) return;
    try {
      if (!loadedRef.current) await load(video);
      if (video.isConnected && !heldRef.current) await video.play();
    } catch (err) {
      // a play() cut short by a pause, or refused by the browser, leaves the
      // button to the viewer
      if (!(err instanceof DOMException)) reset();
    }
  };

  useEffect(() => {
    const video = videoRef.current;
    if (!video) return;
    if (reducedMotion) heldRef.current = true;
    const observer = new IntersectionObserver(
      ([entry]) => {
        if (!entry?.isIntersecting) video.pause();
        else if (!heldRef.current) void play();
      },
      { threshold: 0.35 },
    );
    observer.observe(video);
    return () => {
      observer.disconnect();
      unload();
      soundRef.current?.close();
      soundRef.current = null;
    };
    // play and unload read refs, and the language, which another page changes;
    // reducedMotion is right from the first run
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    const video = videoRef.current;
    // no hls.js, no levels: the browser may play another origin by itself, and
    // listening to that would silence it
    if (!video || !hlsRef.current || !playing || muted || reducedMotion) return;
    soundRef.current ??= listenTo(video);
    return soundRef.current.follow();
  }, [playing, muted, reducedMotion]);

  const toggle = () => {
    heldRef.current = playing;
    if (playing) videoRef.current?.pause();
    else void play();
  };

  return (
    <div ref={frameRef} className="relative mb-16 md:mb-24">
      {/* a wide window crops the film's own black bars, never its picture */}
      <motion.div
        style={{ clipPath }}
        className="h-[max(min(90svh,56.25vw),41.8vw)] w-full bg-black"
      >
        <video
          ref={videoRef}
          aria-label={t.film}
          className="size-full object-cover"
          poster={`${BASE}/poster.webp`}
          preload="none"
          muted={muted}
          playsInline
          disablePictureInPicture
          onPlay={() => setPlaying(true)}
          onPause={() => setPlaying(false)}
          onEnded={() => {
            heldRef.current = true;
          }}
          onError={() => {
            // native HLS only: hls.js reports its own
            if (!hlsRef.current) reset();
          }}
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

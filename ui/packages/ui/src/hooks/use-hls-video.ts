// The globs of the apps do not reach the types of this package
// eslint-disable-next-line @typescript-eslint/triple-slash-reference
/// <reference path="./hls-light.d.ts" />
'use client';

import { useEffect, useRef, useState } from 'react';
import type Hls from 'hls.js';
import type { HlsConfig } from 'hls.js';

import { useReducedMotion } from '@sentinez/ui/hooks/use-reduced-motion';

// The part of the video to be in view for it to play
const IN_VIEW = 0.35;

/**
 * Plays the HLS playlist `src` in the video that takes `videoProps`: while in
 * view, until the viewer stops it with `toggle`, or `hold` does. The player and
 * the film load on the first play. With reduced motion only `toggle` starts it.
 * `hlsRef` is null where the browser plays HLS by itself.
 */
export function useHlsVideo(src: string | undefined, config?: Partial<HlsConfig>) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const hlsRef = useRef<Hls | null>(null);
  // the load under way or done, null when there is none
  const loadRef = useRef<object | null>(null);
  // stopped: coming back in view does not restart it
  const heldRef = useRef(false);
  const [playing, setPlaying] = useState(false);
  const reducedMotion = useReducedMotion();

  const hold = () => {
    heldRef.current = true;
  };

  const unload = () => {
    loadRef.current = null;
    hlsRef.current?.destroy();
    hlsRef.current = null;
    setPlaying(false);
  };

  // back to the poster; the button tries again
  const reset = () => {
    unload();
    hold();
  };

  const load = async (video: HTMLVideoElement, url: string) => {
    const turn = {};
    loadRef.current = turn;
    const { default: HlsPlayer } = await import('hls.js/light');
    // unmounted meanwhile
    if (loadRef.current !== turn) return;
    if (!HlsPlayer.isSupported()) {
      // iOS Safari plays HLS by itself
      video.src = url;
      return;
    }
    const hls = new HlsPlayer({ capLevelToPlayerSize: true, ...config });
    hls.on(HlsPlayer.Events.ERROR, (_, data) => {
      if (data.fatal) reset();
    });
    hls.loadSource(url);
    hls.attachMedia(video);
    hlsRef.current = hls;
  };

  const play = async () => {
    const video = videoRef.current;
    if (!video || !src) return;
    try {
      if (!loadRef.current) await load(video, src);
      if (loadRef.current && !heldRef.current) await video.play();
    } catch (err) {
      // a play() cut short by a pause, or refused by the browser, leaves the
      // button to the viewer
      if (!(err instanceof DOMException)) reset();
    }
  };

  useEffect(() => {
    const video = videoRef.current;
    if (!video) return;
    if (reducedMotion) hold();
    const observer = new IntersectionObserver(
      ([entry]) => {
        if (!entry?.isIntersecting) video.pause();
        else if (!heldRef.current) void play();
      },
      { threshold: IN_VIEW },
    );
    observer.observe(video);
    return () => {
      observer.disconnect();
      unload();
    };
    // play and unload read refs and src
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [src, reducedMotion]);

  const toggle = () => {
    heldRef.current = playing;
    if (playing) videoRef.current?.pause();
    else void play();
  };

  const videoProps = {
    ref: videoRef,
    preload: 'none',
    playsInline: true,
    disablePictureInPicture: true,
    onPlay: () => setPlaying(true),
    onPause: () => setPlaying(false),
    onError: () => {
      // native HLS only: hls.js reports its own
      if (!hlsRef.current) reset();
    },
  } as const;

  return { videoRef, hlsRef, playing, toggle, hold, videoProps };
}

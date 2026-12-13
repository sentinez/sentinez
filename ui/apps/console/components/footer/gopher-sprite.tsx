'use client';

import { CSSProperties, Ref, useEffect, useState } from 'react';

// The 2-bit gopher of Egon Elbre (CC0): 27 frames of 12x14 pixels, in a row
// (github.com/egonelbre/gophers, animation/2bit-sprite); the walk and run
// frames face left
const SHEET = '/assets/gopher-2bit.png';
const FRAMES = 27;
const BLINK = 1;
// The looks: front and up face the viewer, the side ones face left
export const LOOK = { front: 0, up: 2, side: 3, sideUp: 5, sideDown: 6 };
export const WALK = [8, 9, 10, 11, 12, 13, 14, 15];
export const RUN = [16, 17, 18, 19, 20, 21, 22, 23];
// The jump, facing left: crouch (take-off and landing), rise, fall
export const JUMP = { crouch: 24, rise: 25, fall: 26 };

// The idle loop, as [frame, ticks] runs: stand, blink, look up, then look
// around (frames 3 to 7)
const IDLE: [number, number][] = [
  [LOOK.front, 24],
  [BLINK, 1],
  [LOOK.front, 12],
  [LOOK.up, 10],
  [LOOK.front, 6],
  ...[3, 4, 5, 6, 6, 6, 5, 4, 3, 7, 3].map((f): [number, number] => [f, 1]),
  [LOOK.front, 4],
  [BLINK, 1],
];
const TICK_MS = 140;

/**
 * The frame of the idle loop, advancing while active: one render per change
 * of frame, not per tick.
 */
export function useIdleFrame(active: boolean) {
  const [run, setRun] = useState(0);

  useEffect(() => {
    if (!active) return;
    const ticks = IDLE[run]?.[1] ?? 1;
    const id = window.setTimeout(() => setRun((r) => (r + 1) % IDLE.length), ticks * TICK_MS);
    return () => window.clearTimeout(id);
  }, [active, run]);

  return active ? (IDLE[run]?.[0] ?? LOOK.front) : LOOK.front;
}

type GopherSpriteProps = {
  frame: number;
  /** Mirrors the sprite: the walk and run frames then face right. */
  flipped?: boolean;
  className?: string;
  style?: CSSProperties;
  ref?: Ref<HTMLDivElement>;
};

/** One frame of the pixel gopher. */
export function GopherSprite({ frame, flipped, className, style, ref }: GopherSpriteProps) {
  return (
    <div
      ref={ref}
      role="img"
      aria-label="Gopher"
      className={className}
      style={{
        ...style,
        aspectRatio: '12 / 14',
        backgroundImage: `url(${SHEET})`,
        backgroundSize: `${FRAMES * 100}% 100%`,
        backgroundPosition: `${(frame / (FRAMES - 1)) * 100}% 0`,
        backgroundRepeat: 'no-repeat',
        imageRendering: 'pixelated',
        transform: flipped ? 'scaleX(-1)' : undefined,
      }}
    />
  );
}

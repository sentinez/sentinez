'use client';

import { CSSProperties, Ref, useEffect, useState } from 'react';

// The 2-bit gopher of Egon Elbre (CC0): 27 frames of 12x14 pixels, in a row
// (github.com/egonelbre/gophers, animation/2bit-sprite); the walk and run
// frames face left
// The sheet inlined (530 bytes), so no app ships it
const SHEET = 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAUQAAAAOCAMAAABggJVKAAAAD1BMVEX///8AAAD///9i0PWzfUdkSY4xAAAABXRSTlMA/////xzQJlIAAAGtSURBVFiF1ZaBbsMgDEQN+P+/eSEOcICPEmXptEilz8n5sD0yVeTfXymVpecdTf5y5Hi/s6QB8Z55W8gLfZrrs10zow/T9HrHEyU8SE4G4/2CXuOx/phijFcQa8B7RA3mftTL4N8/yJDXPjmEfD+vw8bAISSTsQYSb3KLMZdwiEcJps9wBdSz00Au8296GXLhgcG5ds3jfUw2OqZ3adp9u6YhkiZ3uGtyg9/wfzbEcyLnyocIg8OBfnWI5KRTT3bSqf+T1xnv77x6+Gp/83WW0PaSFNq+xBM1mMv8U9FLy9UjUGOt/6RDLYIxbHyXSZO3cxlbt9ZNioZL/zjlLv1R73Ge4bHjGdp0ff5otGIsdNIo4TlXKydgq7MGHQ+eWvZNqQRXrvb+PRdPbfrzAW41bOyzThvf5aubmbtCgZXkXn9U6H7ts+jL1+jI6ul7m3u/E1/hnSa/zbqtFxl/uTL+g2bgxOlSX8499kIOB/YLei0J2pLV9wfWWmUzfZv1pqaxVo1q0WNjonUxFe3L0wsOovrLpMcsnUxE1T5vcYMpAA2UdFcvrsKx+g29c/0A9pAfkdKGGGUAAAAASUVORK5CYII=';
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

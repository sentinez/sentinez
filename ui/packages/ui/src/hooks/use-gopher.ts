'use client';

import { RefObject, useEffect, useState } from 'react';
import { JUMP, LOOK, RUN, WALK } from '@sentinez/ui/core/gopher-sprite';

// The gaits: speed in px per second, px travelled per frame of the cycle;
// past RUN_FROM px from the pointer the gopher runs
const WALKING = { speed: 90, stride: 7, frames: WALK };
const RUNNING = { speed: 280, stride: 14, frames: RUN };
const RUN_FROM = 160;
const gaitOf = (dx: number) => (Math.abs(dx) > RUN_FROM ? RUNNING : WALKING);
// The jump: take-off speed and gravity in px/s and px/s², crouch on landing
const JUMP_SPEED = 520;
const GRAVITY = 1800;
const LAND_SECONDS = 0.1;
// The slope past which a side look turns up or down
const LOOK_SLOPE = 0.5;

/** The frame of the gopher, and whether it is mirrored to face right. */
type Pose = { frame: number; flipped: boolean };

type Point = { x: number; y: number };

/** The pose of a standing gopher at centre looking at the pointer. */
function lookAt(centre: Point, halfWidth: number, pointer: Point): Pose {
  const dx = pointer.x - centre.x;
  const dy = pointer.y - centre.y;
  if (Math.abs(dx) < halfWidth) {
    return { frame: dy < 0 ? LOOK.up : LOOK.front, flipped: false };
  }
  const slope = dy / Math.abs(dx);
  let frame = LOOK.side;
  if (slope < -LOOK_SLOPE) frame = LOOK.sideUp;
  else if (slope > LOOK_SLOPE) frame = LOOK.sideDown;
  return { frame, flipped: dx > 0 };
}

type GopherState = {
  /** The pose, or null when it has nothing to look at: the idle loop plays. */
  pose: Pose | null;
  /** Whether the gopher is on screen in a visible tab. */
  visible: boolean;
};

/**
 * Drives the gopher, positioned by its `left` in its box: it runs after the
 * pointer over the area (walking when close), looks at it when standing, and
 * jumps on Space while on screen and nothing has the focus. Still when
 * motion is reduced.
 */
export function useGopher(
  areaRef: RefObject<HTMLElement | null>,
  boxRef: RefObject<HTMLElement | null>,
  gopherRef: RefObject<HTMLElement | null>,
  reduced: boolean,
): GopherState {
  const [pose, setPose] = useState<Pose | null>(null);
  const [visible, setVisible] = useState(false);

  useEffect(() => {
    const area = areaRef.current;
    const box = boxRef.current;
    const gopher = gopherRef.current;
    if (!area || !box || !gopher || reduced) return;

    let x = gopher.offsetLeft;
    let target = x;
    let travelled = 0;
    let facingRight = false;
    // The pointer, relative to the box
    let pointer: Point | null = null;
    let height = 0;
    let vy = 0;
    let landing = 0;
    let onScreen = false;
    let last = 0;
    let raf = 0;
    // The sizes, measured on resize only
    let gopherW = gopher.offsetWidth;
    let gopherH = gopher.offsetHeight;
    let maxX = box.clientWidth - gopherW;

    const airborne = () => height > 0 || vy > 0;
    const clamp = (v: number) => Math.min(Math.max(v, 0), maxX);
    const place = () => {
      gopher.style.left = `${x}px`;
      gopher.style.marginTop = `${-height}px`;
    };
    const show = (next: Pose | null) =>
      setPose((p) =>
        p && next && p.frame === next.frame && p.flipped === next.flipped ? p : next,
      );

    // Moves the gopher by dt seconds; returns whether it still moves
    const step = (dt: number) => {
      const dx = target - x;
      const moving = Math.abs(dx) >= 1;
      if (moving) {
        const d = Math.sign(dx) * Math.min(Math.abs(dx), gaitOf(dx).speed * dt);
        x += d;
        travelled += Math.abs(d);
        facingRight = dx > 0;
      }
      const flying = airborne();
      if (flying) {
        vy -= GRAVITY * dt;
        height = Math.max(0, height + vy * dt);
        if (height === 0) {
          vy = 0;
          landing = LAND_SECONDS;
        }
      } else if (landing > 0) {
        landing = Math.max(0, landing - dt);
      }
      place();
      return moving || flying || landing > 0;
    };

    const frameOf = (): Pose | null => {
      if (airborne()) return { frame: vy > 0 ? JUMP.rise : JUMP.fall, flipped: facingRight };
      if (landing > 0) return { frame: JUMP.crouch, flipped: facingRight };
      const dx = target - x;
      if (Math.abs(dx) >= 1) {
        const { stride, frames } = gaitOf(dx);
        const i = Math.floor(travelled / stride) % frames.length;
        return { frame: frames[i] ?? frames[0]!, flipped: dx > 0 };
      }
      if (!pointer) return null;
      const centre = { x: x + gopherW / 2, y: gopherH / 2 - height };
      return lookAt(centre, gopherW / 2, pointer);
    };

    const tick = (now: number) => {
      const dt = last ? Math.min((now - last) / 1000, 0.05) : 0;
      last = now;
      const active = step(dt);
      show(frameOf());
      if (active) {
        raf = requestAnimationFrame(tick);
      } else {
        raf = 0;
        last = 0;
      }
    };
    const wake = () => {
      if (!raf) raf = requestAnimationFrame(tick);
    };

    const onMove = (e: PointerEvent) => {
      const rect = box.getBoundingClientRect();
      pointer = { x: e.clientX - rect.left, y: e.clientY - rect.top };
      target = clamp(pointer.x - gopherW / 2);
      wake();
    };
    const onLeave = () => {
      pointer = null;
      if (!raf) show(null);
    };
    const onKey = (e: KeyboardEvent) => {
      // Space belongs to the focused control, if any
      if (e.code !== 'Space' || e.repeat || !onScreen || e.target !== document.body) return;
      e.preventDefault();
      if (airborne()) return;
      vy = JUMP_SPEED;
      landing = 0;
      wake();
    };
    const syncVisible = () => setVisible(onScreen && document.visibilityState === 'visible');

    // A resized box keeps the gopher at the same share of its width
    let boxW = box.clientWidth;
    const resize = new ResizeObserver(() => {
      const w = box.clientWidth;
      // Hidden (display: none): nothing to measure, keep the place
      if (w === 0) return;
      gopherW = gopher.offsetWidth;
      gopherH = gopher.offsetHeight;
      maxX = w - gopherW;
      if (boxW > 0) {
        x *= w / boxW;
        target *= w / boxW;
      }
      boxW = w;
      x = clamp(x);
      target = clamp(target);
      place();
    });
    const intersect = new IntersectionObserver(([entry]) => {
      onScreen = entry?.isIntersecting ?? false;
      syncVisible();
    });

    area.addEventListener('pointermove', onMove);
    area.addEventListener('pointerleave', onLeave);
    window.addEventListener('keydown', onKey);
    document.addEventListener('visibilitychange', syncVisible);
    resize.observe(box);
    intersect.observe(box);
    return () => {
      area.removeEventListener('pointermove', onMove);
      area.removeEventListener('pointerleave', onLeave);
      window.removeEventListener('keydown', onKey);
      document.removeEventListener('visibilitychange', syncVisible);
      resize.disconnect();
      intersect.disconnect();
      cancelAnimationFrame(raf);
    };
  }, [areaRef, boxRef, gopherRef, reduced]);

  return { pose, visible };
}

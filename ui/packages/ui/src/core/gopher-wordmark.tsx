'use client';

import { RefObject, useRef } from 'react';
import { useReducedMotion } from '@sentinez/ui/hooks/use-reduced-motion';
import { GopherSprite, useIdleFrame } from '@sentinez/ui/core/gopher-sprite';
import { useGopher } from '@sentinez/ui/hooks/use-gopher';

// `SENTINÉZ` in Phudu SemiBold at a font size of 1000 units, baseline at 0:
// the measures of the font, so the gopher stands on the cap line, first on
// the `Z`
const WIDTH = 3634;
const CAP_TOP = -700;
const Z_START = 3135;

// The gopher, 12x14 pixels
const GOPHER_W = 360;
const GOPHER_H = GOPHER_W * (14 / 12);
const GOPHER_X = (Z_START + WIDTH) / 2 - GOPHER_W / 2;
const TOP = CAP_TOP - GOPHER_H;
const HEIGHT = 30 - TOP;

// The gopher's first place; it then moves by its `left`, in px
const GOPHER_STYLE = {
  left: `${(GOPHER_X / WIDTH) * 100}%`,
  width: `${(GOPHER_W / WIDTH) * 100}%`,
};

// Hoisted: the text does not re-render with the gopher's frames; black on
// light, white on dark
const TEXT = (
  <svg
    viewBox={`0 ${TOP} ${WIDTH} ${HEIGHT}`}
    className="block w-full"
    role="img"
    aria-label="SENTINÉZ"
  >
    {/* textLength keeps the width if the font falls back */}
    <text
      x={0}
      y={0}
      fontSize={1000}
      fontWeight={600}
      textLength={WIDTH}
      lengthAdjust="spacingAndGlyphs"
      className="fill-foreground font-['Phudu',sans-serif]"
    >
      SENTINÉZ
    </text>
  </svg>
);

/**
 * The `SENTINÉZ` wordmark, as wide as its container, with the gopher on top:
 * it runs after the pointer over the area, looks at it and jumps on Space.
 */
export function GopherWordmark({ areaRef }: { areaRef: RefObject<HTMLElement | null> }) {
  const boxRef = useRef<HTMLDivElement>(null);
  const gopherRef = useRef<HTMLDivElement>(null);
  const reduced = useReducedMotion();
  const { pose, visible } = useGopher(areaRef, boxRef, gopherRef, reduced);
  const idle = useIdleFrame(pose === null && visible && !reduced);

  return (
    <div ref={boxRef} className="relative w-full max-w-2xl select-none">
      {TEXT}
      <GopherSprite
        ref={gopherRef}
        frame={pose?.frame ?? idle}
        flipped={pose?.flipped}
        className="absolute top-0"
        style={GOPHER_STYLE}
      />
    </div>
  );
}

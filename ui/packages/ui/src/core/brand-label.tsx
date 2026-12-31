import { BARS } from '@sentinez/ui/core/sentinez-logo';
import { cn } from '@sentinez/ui/lib/utils';

// The QR code of the site, in capitals: only those fit its smallest size, 21
// modules a side, and the scheme and the host take any case. Made with
// qrencode -l M -v 1 -m 0 -t ASCII HTTPS://S6Z.IO.VN
const QR = [
  '#######.......#######',
  '#.....#.#.#...#.....#',
  '#.###.#...###.#.###.#',
  '#.###.#..##.#.#.###.#',
  '#.###.#.#..##.#.###.#',
  '#.....#....#..#.....#',
  '#######.#.#.#.#######',
  '.........#...........',
  '#.#.#.#..##.#...#..#.',
  '####...##..#.###.####',
  '.#.####...##...#.....',
  '...#.#.....###.##....',
  '##..#.#..###....#...#',
  '........#.##..#.#...#',
  '#######..#..####.##..',
  '#.....#..#####.#...#.',
  '#.###.#.#.##..###.#..',
  '#.###.#..#.####....#.',
  '#.###.#.#.#..#.#....#',
  '#.....#..#.#..#..#.##',
  '#######.#...#.##.#..#',
];

// The corner squares a scanner looks for: 7 modules a side, drawn whole
const FINDER = 7;
const FINDERS = [
  [0, 0],
  [QR.length - FINDER, 0],
  [0, QR.length - FINDER],
] as const;
// How wide a bar of the code is, of its module
const BAR_WIDTH = 0.7;

function inFinder(x: number, y: number) {
  return FINDERS.some(([fx, fy]) => x >= fx && x < fx + FINDER && y >= fy && y < fy + FINDER);
}

/**
 * The modules of the code but its finders, those above one another joined into
 * bars, as those of the mark: an SVG path, a unit a module
 */
function qrBars() {
  const dark = (x: number, y: number) => QR[y]?.[x] === '#' && !inFinder(x, y);
  let path = '';
  for (let x = 0; x < QR.length; x++) {
    for (let y = 0; y < QR.length; y++) {
      if (!dark(x, y)) continue;
      const top = y;
      while (dark(x, y + 1)) y++;
      const height = y + 1 - top;
      path += `M${x + (1 - BAR_WIDTH) / 2} ${top}h${BAR_WIDTH}v${height}h-${BAR_WIDTH}z`;
    }
  }
  return path;
}

const QR_BARS = qrBars();

const BLUE = '#0504AA';
const WIDTH = 261;
const HEIGHT = 81;
// Its size on a page, of the drawing: at two thirds the code is hard to scan
const SCALE = 0.75;

/**
 * The "Protected and secured by SENTINÉZ" label: the mark, the name and a QR
 * code of the site, on the official blue in both themes. The page loads the font
 * of the name (custom.css).
 */
export function BrandLabel({ className }: { className?: string }) {
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
      width={WIDTH * SCALE}
      height={HEIGHT * SCALE}
      role="img"
      aria-label="Protected and secured by Sentinéz, with a QR code to s6z.io.vn"
      fill="#fff"
      className={cn('h-auto max-w-full shrink-0', className)}
    >
      <rect width={WIDTH} height={HEIGHT} fill={BLUE} />
      {/* textLength keeps both lines as wide as each other if a font falls back */}
      <text x={12} y={18.5} fontSize={13.4} textLength={152} className="font-sans">
        Protected and secured by
      </text>
      <g transform="translate(12 46) scale(0.0325) translate(-120 -120)">
        {BARS.map(([x, y, height]) => (
          <rect key={x} x={x} y={y} width={80} height={height} />
        ))}
      </g>
      <text
        x={47}
        y={72}
        fontSize={32}
        fontWeight={700}
        textLength={117}
        lengthAdjust="spacingAndGlyphs"
        className="font-['Phudu',sans-serif]"
      >
        SENTINÉZ
      </text>
      {/* the white around the code is its quiet zone: 2 modules, of the 4 of the standard */}
      <rect x={183} y={3} width={75} height={75} />
      <g transform="translate(189 9) scale(3)" fill={BLUE}>
        <path d={QR_BARS} />
        {FINDERS.map(([x, y]) => (
          <g key={`${x}-${y}`} transform={`translate(${x} ${y})`}>
            <rect x={0.5} y={0.5} width={6} height={6} rx={0.9} fill="none" stroke={BLUE} />
            <rect x={2} y={2} width={3} height={3} rx={0.4} />
          </g>
        ))}
      </g>
    </svg>
  );
}

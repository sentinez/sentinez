// The drawing of the images of a recap, on a canvas: a story, as the social
// networks take them. An image looks the same whatever the theme of the
// console, so its colors are its own, not theme variables.

import { sleep } from '@/lib/delays';
import { type Slide, type SlideKind, type SlideStat, textOf } from './slides';

export const POSTER_WIDTH = 1080;
export const POSTER_HEIGHT = 1920;

const MARGIN = 88;
const INNER = POSTER_WIDTH - 2 * MARGIN;
// The networks cover the top and the bottom of a story with their own bars
const HEADER_BASELINE = 220;
// The logo: the mark, then the name on its baseline. The mark is taller than the
// capitals of the name and centered on them; at 80 its bars are whole pixels.
const LOGO_BASELINE = 1732;
const MARK_HEIGHT = 80;
const NAME_HEIGHT = 66;
const LOGO_GAP = 25;
// The capitals, the accent above them and a margin
const LOGO_BAND = 110;
// The drawing in the file of each, without its empty border; top and bottom are
// those of the capitals
const MARK = { url: '/assets/sz.png', left: 120, right: 920, top: 120, bottom: 920 };
const NAME = { url: '/assets/sentinez-semibold.png', left: 1, right: 2977, top: 168, bottom: 753 };

interface Palette {
  background: string;
  ink: string;
  /** What the image is about: the peak, the hits, the first of a ranking */
  accent: string;
  /** The rest of the drawing */
  soft: string;
}

const PALETTES: Record<SlideKind, Palette> = {
  summary: { background: '#0503a8', ink: '#ffffff', accent: '#c6ff4a', soft: '#5f7dff' },
  traffic: { background: '#c6ff4a', ink: '#070552', accent: '#ff4f2e', soft: '#0503a8' },
  security: { background: '#ff4f2e', ink: '#1d0333', accent: '#ffe9d6', soft: '#c92f12' },
  delivery: { background: '#bcd3ff', ink: '#070552', accent: '#0503a8', soft: '#8fb0f5' },
  countries: { background: '#1d0333', ink: '#ffd9f3', accent: '#ff8ad8', soft: '#4a1470' },
};

interface Pen {
  ctx: CanvasRenderingContext2D;
  family: string;
  colors: Palette;
}

interface TextStyle {
  size: number;
  weight?: number;
  color?: string;
  align?: CanvasTextAlign;
  maxWidth?: number;
}

const fontOf = (pen: Pen, size: number, weight: number) => `${weight} ${size}px ${pen.family}`;

/** One line of text, made smaller to fit maxWidth; its size */
function write(pen: Pen, text: string, x: number, y: number, style: TextStyle): number {
  const { ctx } = pen;
  const { size, weight = 700, color = pen.colors.ink, align = 'left', maxWidth = INNER } = style;
  ctx.font = fontOf(pen, size, weight);
  const width = ctx.measureText(text).width;
  const fitted = width > maxWidth ? Math.floor((size * maxWidth) / width) : size;
  ctx.font = fontOf(pen, fitted, weight);
  ctx.fillStyle = color;
  ctx.textAlign = align;
  ctx.fillText(text, x, y);
  return fitted;
}

/** Text over as many lines as it takes; the baseline of the last one */
function writeLines(pen: Pen, text: string, y: number, size: number, weight = 800): number {
  const { ctx } = pen;
  ctx.font = fontOf(pen, size, weight);
  const lines: string[] = [];
  for (const word of text.split(' ')) {
    const last = lines.at(-1);
    const longer = last === undefined ? word : `${last} ${word}`;
    if (last === undefined || ctx.measureText(longer).width > INNER) lines.push(word);
    else lines[lines.length - 1] = longer;
  }
  lines.forEach((line, i) => write(pen, line, MARGIN, y + i * size * 1.12, { size, weight }));
  return y + (lines.length - 1) * size * 1.12;
}

/** The number of an image, as large as fits, and what it counts under it */
function writeHero(pen: Pen, value: string, headline: string): number {
  const size = write(pen, value, MARGIN - 8, 560, { size: 340, weight: 900, maxWidth: INNER + 16 });
  // a long number is smaller: what follows does not move
  return writeLines(pen, headline, 560 + Math.max(110, size * 0.45), 80);
}

/** Bars standing on both sides of a line, as those of the Sentinéz mark */
function drawBars(pen: Pen, bars: number[], top: number, height: number) {
  const { ctx, colors } = pen;
  const most = Math.max(1, ...bars);
  const peak = bars.indexOf(most);
  const step = INNER / Math.max(1, bars.length);
  const width = step * 0.62;
  bars.forEach((value, i) => {
    const h = Math.max(6, (value / most) * height);
    ctx.fillStyle = i === peak ? colors.accent : colors.soft;
    ctx.fillRect(MARGIN + i * step + (step - width) / 2, top + (height - h) / 2, width, h);
  });
}

function drawStat(pen: Pen, stat: SlideStat, x: number, y: number, maxWidth: number, size: number) {
  write(pen, stat.label, x, y, { size: 34, weight: 500, maxWidth });
  write(pen, stat.value, x, y + size * 1.05, { size, weight: 900, maxWidth });
}

// The blocks of the hit rate: a hundred of them, one per percent
const WAFFLE_SIDE = 10;

function drawWaffle(pen: Pen, share: number, top: number, size: number) {
  const { ctx, colors } = pen;
  const step = size / WAFFLE_SIDE;
  const filled = Math.round(share * WAFFLE_SIDE ** 2);
  for (let i = 0; i < WAFFLE_SIDE ** 2; i++) {
    // filled from the bottom up
    const row = WAFFLE_SIDE - 1 - Math.floor(i / WAFFLE_SIDE);
    ctx.fillStyle = i < filled ? colors.accent : colors.soft;
    ctx.fillRect(MARGIN + (i % WAFFLE_SIDE) * step, top + row * step, step * 0.84, step * 0.84);
  }
}

function drawSlide(pen: Pen, slide: Slide) {
  const { ctx, colors } = pen;
  switch (slide.kind) {
    case 'summary': {
      const bottom = writeLines(pen, slide.headline, 400, 116, 900);
      // the numbers keep their place above the logo, the bars take what is left
      const top = 1050;
      drawBars(pen, slide.bars, bottom + 80, top - 100 - (bottom + 80));
      const column = INNER / 2;
      slide.stats.forEach((stat, i) =>
        drawStat(
          pen,
          stat,
          MARGIN + (i % 2) * column,
          top + Math.floor(i / 2) * 210,
          column - 32,
          96,
        ),
      );
      return;
    }
    case 'traffic': {
      const bottom = writeHero(pen, slide.value, slide.headline);
      drawBars(pen, slide.bars, bottom + 100, 1420 - bottom - 100);
      write(pen, slide.note, MARGIN, 1520, { size: 44 });
      return;
    }
    case 'security': {
      const bottom = writeHero(pen, slide.value, slide.headline);
      const top = bottom + 150;
      write(pen, slide.rowsTitle, MARGIN, top, { size: 44 });
      slide.rows.forEach((row, i) => {
        const y = top + 50 + i * 200;
        ctx.fillStyle = colors.soft;
        ctx.fillRect(MARGIN, y + 70, INNER, 72);
        ctx.fillStyle = colors.accent;
        ctx.fillRect(MARGIN, y + 70, INNER * row.share, 72);
        write(pen, row.label, MARGIN, y + 48, { size: 42, weight: 500, maxWidth: INNER - 220 });
        write(pen, row.value, MARGIN + INNER, y + 48, { size: 52, weight: 900, align: 'right' });
      });
      return;
    }
    case 'delivery': {
      const bottom = writeHero(pen, slide.value, slide.headline);
      const top = bottom + 90;
      const size = Math.min(540, 1560 - top);
      drawWaffle(pen, slide.share, top, size);
      const x = MARGIN + size + 40;
      slide.stats.forEach((stat, i) =>
        drawStat(pen, stat, x, top + 34 + (i * size) / 3, POSTER_WIDTH - MARGIN - x, 80),
      );
      return;
    }
    case 'countries': {
      const top = writeLines(pen, slide.headline, 390, 108, 900) + 150;
      const step = (1580 - top) / slide.rows.length;
      slide.rows.forEach((row, i) => {
        const y = top + i * Math.min(step, 210);
        const color = i === 0 ? colors.accent : colors.ink;
        write(pen, String(i + 1), MARGIN, y + 60, { size: 88, weight: 900, color });
        write(pen, row.label, MARGIN + 100, y + 54, { size: 68, color, maxWidth: INNER - 330 });
        write(pen, row.value, MARGIN + INNER, y + 54, {
          size: 52,
          weight: 500,
          align: 'right',
          color,
        });
        ctx.fillStyle = colors.soft;
        ctx.fillRect(MARGIN + 100, y + 92, INNER - 100, 16);
        ctx.fillStyle = color;
        ctx.fillRect(MARGIN + 100, y + 92, (INNER - 100) * row.share, 16);
      });
      return;
    }
  }
}

/** text starting with a capital: the months have none in Vietnamese */
const capitalOf = (text: string) => text.charAt(0).toUpperCase() + text.slice(1);

function canvasOf(width: number, height: number) {
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext('2d');
  if (!ctx) throw new Error('no 2d canvas');
  return { canvas, ctx };
}

async function loadImage(url: string): Promise<HTMLImageElement> {
  const image = new Image();
  image.src = url;
  await image.decode();
  return image;
}

interface Logo {
  mark: HTMLImageElement;
  name: HTMLImageElement;
}

let logoLoad: Promise<Logo> | undefined;

/** The logo, decoded once for every dialog; a failed load is tried again */
function loadLogo(): Promise<Logo> {
  logoLoad ??= Promise.all([loadImage(MARK.url), loadImage(NAME.url)]).then(
    ([mark, name]) => ({ mark, name }),
    (err: unknown) => {
      logoLoad = undefined;
      throw err;
    },
  );
  return logoLoad;
}

/** The logo in the ink of the image, whatever its own color */
function drawLogo(pen: Pen, { mark, name }: Logo) {
  // Tinted apart, on a canvas of its band only: just its own pixels take the color
  const top = LOGO_BASELINE - LOGO_BAND + 10;
  const { canvas, ctx } = canvasOf(INNER, LOGO_BAND);
  ctx.imageSmoothingQuality = 'high';
  const middle = LOGO_BASELINE - top - NAME_HEIGHT / 2;
  // image at x, scaled for its box to be height tall, centered on the middle of
  // the capitals; where it ends
  const put = (image: HTMLImageElement, box: typeof MARK, height: number, x: number) => {
    const scale = height / (box.bottom - box.top);
    ctx.drawImage(
      image,
      x - box.left * scale,
      middle + height / 2 - box.bottom * scale,
      image.naturalWidth * scale,
      image.naturalHeight * scale,
    );
    return x + (box.right - box.left) * scale;
  };
  put(name, NAME, NAME_HEIGHT, put(mark, MARK, MARK_HEIGHT, 0) + LOGO_GAP);
  ctx.globalCompositeOperation = 'source-in';
  ctx.fillStyle = pen.colors.ink;
  ctx.fillRect(0, 0, INNER, LOGO_BAND);
  pen.ctx.drawImage(canvas, MARGIN, top);
}

/**
 * Loads what draws text. Only the first family: the fallback next/font adds is
 * a local Arial, whose load fails where it is not installed. Without the fonts
 * the images are still drawn, in the one the system has.
 */
async function loadFonts(families: string, text: string) {
  const family = families.split(',')[0];
  await Promise.allSettled(
    [500, 700, 800, 900].map((weight) => document.fonts.load(`${weight} 80px ${family}`, text)),
  );
}

function drawPoster(slide: Slide, family: string, logo: Logo): Promise<Blob> {
  const { canvas, ctx } = canvasOf(POSTER_WIDTH, POSTER_HEIGHT);
  const pen: Pen = { ctx, family, colors: PALETTES[slide.kind] };
  ctx.fillStyle = pen.colors.background;
  ctx.fillRect(0, 0, POSTER_WIDTH, POSTER_HEIGHT);
  write(pen, capitalOf(slide.period), MARGIN, HEADER_BASELINE, { size: 48 });
  drawSlide(pen, slide);
  drawLogo(pen, logo);
  return new Promise((resolve, reject) => {
    canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new Error('no image'))), 'image/png');
  });
}

/**
 * The PNG images of slides, in their order. One at a time: drawn in one go they
 * block the page long enough to be felt.
 */
export async function* drawPosters(slides: Slide[]): AsyncGenerator<Blob> {
  const family = getComputedStyle(document.body).fontFamily;
  // A canvas does not wait for the fonts: the page may not have used these
  // weights yet, nor these letters, each alphabet being a file of its own
  const text = slides.map(textOf).join('');
  const [logo] = await Promise.all([loadLogo(), loadFonts(family, text)]);

  for (const slide of slides) {
    yield await drawPoster(slide, family, logo);
    await sleep(0);
  }
}

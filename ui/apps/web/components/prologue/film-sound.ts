import { motionValue } from 'motion/react';

import { LEVEL_DOT, LEVEL_REST } from '@sentinez/ui/core/sentinez-logo';

/**
 * The heights of the seven music bars of the film's sound right now, 1 for a
 * tall bar of the mark, from the left; null while the film makes no
 * sound. The mark of the header turns into them.
 */
export const filmLevels = motionValue<readonly number[] | null>(null);

// The bands, in Hz, one for each bar of the mark from the left: the low ones,
// which carry the score, in the middle
const BANDS: [number, number][] = [
  [650, 1300],
  [200, 350],
  [60, 110],
  [30, 60],
  [110, 200],
  [350, 650],
  [1300, 4000],
];

// The level of each bar at its highest, lower towards the edges; in silence it
// is a dot
const HIGH = [0.5, 0.85, 1.1, 1.2, 1.1, 0.85, 0.5];

// Fine enough to tell the low bands apart: 23 Hz a bin at 48 kHz
const FFT_SIZE = 2048;
// Quieter than this is silence
const FLOOR_DB = -100;
// The score holds long low notes: a band is measured against its own recent
// average, so that only what stands out of it moves a bar
const AVERAGE_SECONDS = 1;
const RANGE_DB = 12;
// What a steady note keeps of the range
const STEADY_DB = 3;
const ATTACK_SECONDS = 0.06;
const RELEASE_SECONDS = 0.22;

/** The part of the way to a target covered in dt, whatever the frame rate */
const ease = (dt: number, seconds: number) => 1 - Math.exp(-dt / seconds);

export interface FilmSound {
  /** Publishes the levels at each frame, until the returned stop */
  follow: () => () => void;
  close: () => void;
}

/**
 * Listens to the sound of a video, which goes through an audio context from
 * then on: once per element, and only for a source of this origin (hls.js), as
 * the browser silences any other. The sound is left alone until the browser
 * lets the context run, which takes a gesture of the viewer.
 */
export function listenTo(video: HTMLVideoElement): FilmSound {
  const context = new AudioContext();
  const analyser = context.createAnalyser();
  analyser.fftSize = FFT_SIZE;
  // smoothed below, by time and not by frame
  analyser.smoothingTimeConstant = 0;
  const bins = new Float32Array(analyser.frequencyBinCount);
  const binHz = context.sampleRate / FFT_SIZE;
  let routed = false;

  const update = () => {
    if (context.state === 'closed') return;
    if (context.state !== 'running') {
      // refused, or interrupted by a call: a stopped context mutes the film
      context.resume().catch(() => {});
      return;
    }
    if (routed) return;
    routed = true;
    const source = context.createMediaElementSource(video);
    source.connect(context.destination);
    source.connect(analyser);
  };
  context.addEventListener('statechange', update);

  /** The loudness of a band, in dB */
  const loudness = ([from, to]: [number, number]) => {
    const first = Math.max(1, Math.round(from / binHz));
    const last = Math.max(first, Math.round(to / binHz) - 1);
    let power = 0;
    for (let i = first; i <= last; i++) power += 10 ** (bins[i]! / 10);
    return Math.max(FLOOR_DB, 10 * Math.log10(power / (last - first + 1)));
  };

  const follow = () => {
    update();
    let frame = 0;
    let before = performance.now();
    let averages = BANDS.map(() => FLOOR_DB);
    let levels = LEVEL_REST;

    const tick = (now: number) => {
      frame = requestAnimationFrame(tick);
      if (!routed) return;
      const dt = Math.max(0, now - before) / 1000;
      before = now;
      analyser.getFloatFrequencyData(bins);
      const db = BANDS.map(loudness);
      // no further below than a full bar: after a silence it would take seconds
      // to catch up, with the bars stuck at the top
      averages = averages.map((average, i) =>
        Math.max(average + (db[i]! - average) * ease(dt, AVERAGE_SECONDS), db[i]! - RANGE_DB),
      );
      levels = levels.map((level, i) => {
        const above = db[i]! > FLOOR_DB ? db[i]! - averages[i]! + STEADY_DB : 0;
        const target =
          LEVEL_DOT + (HIGH[i]! - LEVEL_DOT) * Math.min(1, Math.max(0, above / RANGE_DB));
        return (
          level + (target - level) * ease(dt, target > level ? ATTACK_SECONDS : RELEASE_SECONDS)
        );
      });
      filmLevels.set(levels);
    };
    frame = requestAnimationFrame(tick);

    return () => {
      cancelAnimationFrame(frame);
      filmLevels.set(null);
    };
  };

  const close = () => {
    context.removeEventListener('statechange', update);
    void context.close();
  };

  return { follow, close };
}

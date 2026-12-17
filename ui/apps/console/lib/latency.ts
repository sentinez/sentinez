import type { useFormatter } from 'next-intl';

/** A latency in microseconds, as milliseconds with a decimal, e.g. "2.5 ms" */
export function latencyMs(format: ReturnType<typeof useFormatter>, micros: number): string {
  return `${format.number(micros / 1000, { maximumFractionDigits: 1 })} ms`;
}

/** A time in micros, in seconds from one: short enough for the axis of a chart */
export function durationOf(format: ReturnType<typeof useFormatter>, micros: number): string {
  if (Math.abs(micros) < 1_000_000) return latencyMs(format, micros);
  return `${format.number(micros / 1_000_000, { maximumFractionDigits: 1 })} s`;
}

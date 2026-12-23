// Counts in the short form of the charts and their tables: 999, 1K, 1.2K,
// 3.4M, 1B. Always the K / M / B suffixes (the en form), whatever the locale:
// vi would write "1,2 N" and "3,4 Tr".
const _compact = new Intl.NumberFormat('en', {
  notation: 'compact',
  maximumFractionDigits: 1,
});

/** A count in its short form, e.g. 1234 as "1.2K" */
export function compactNumber(n: number): string {
  return _compact.format(n);
}

/** Bytes in their short form, in powers of 1000, e.g. 23.7e9 as "23.7GB" */
export function compactBytes(n: number): string {
  // The billions of a count are the G of the bytes
  return `${compactNumber(n).replace('B', 'G')}B`;
}

// A share told by useFormatter().number, of its fraction: one decimal at most
export const SHARE_FORMAT = { style: 'percent', maximumFractionDigits: 1 } as const;

/** The item of the greatest value, the first of them; null when none is above 0 */
export const peakOf = <T>(items: readonly T[], valueOf: (item: T) => number): T | null =>
  items.reduce<T | null>(
    (peak, item) => (valueOf(item) > (peak ? valueOf(peak) : 0) ? item : peak),
    null,
  );

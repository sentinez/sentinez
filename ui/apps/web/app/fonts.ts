import { Roboto, Roboto_Mono } from 'next/font/google';

// The fonts of the console, for the root layout and for global-error, which
// replaces it

export const fontSans = Roboto({
  subsets: ['latin', 'vietnamese'],
  variable: '--font-sans',
});

export const fontMono = Roboto_Mono({
  subsets: ['latin', 'vietnamese'],
  variable: '--font-mono',
});

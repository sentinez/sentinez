import { Roboto, Roboto_Mono } from 'next/font/google';

// The fonts of the root layout, and of global-error, which replaces it

export const roboto = Roboto({ subsets: ['latin'], variable: '--font-sans' });

export const fontMono = Roboto_Mono({
  subsets: ['latin', 'vietnamese'],
  variable: '--font-mono',
});

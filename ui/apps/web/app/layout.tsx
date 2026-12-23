import { Roboto, Roboto_Mono } from 'next/font/google';

import '@sentinez/ui/globals.css';
import '@sentinez/ui/custom.css';

import { Providers } from '@/components/providers';
import { siteMetadata } from '@/lib/metadata';

// the fonts of the console
const fontSans = Roboto({
  subsets: ['latin', 'vietnamese'],
  variable: '--font-sans',
});

const fontMono = Roboto_Mono({
  subsets: ['latin', 'vietnamese'],
  variable: '--font-mono',
});

export const metadata = siteMetadata('en');

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en" suppressHydrationWarning>
      <body className={`${fontSans.variable} ${fontMono.variable} font-sans antialiased `}>
        <Providers>{children}</Providers>
      </body>
    </html>
  );
}

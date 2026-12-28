import '@sentinez/ui/globals.css';
import '@sentinez/ui/custom.css';

import { Providers } from '@/components/providers';
import { siteMetadata } from '@/lib/metadata';
import { fontMono, fontSans } from './fonts';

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

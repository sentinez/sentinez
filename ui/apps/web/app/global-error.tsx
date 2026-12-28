'use client';

import { useEffect, useState } from 'react';

import '@sentinez/ui/globals.css';
import '@sentinez/ui/custom.css';

import { cn } from '@sentinez/ui/lib/utils';
import { PageError, type PageErrorProps } from '@/components/page-error';
import { langOfPath, type Lang } from '@/lib/lang';
import { fontMono, fontSans } from './fonts';

/** Whether next-themes shows the dark theme: the one kept, or the OS's */
function isDark(): boolean {
  const theme = localStorage.getItem('theme');
  if (theme !== 'system') return theme === 'dark';
  return window.matchMedia('(prefers-color-scheme: dark)').matches;
}

/** An error of the root layout, which this page replaces, providers included */
export default function GlobalError(props: PageErrorProps) {
  // read once mounted: the server render has neither
  const [lang, setLang] = useState<Lang>('en');
  const [dark, setDark] = useState(false);

  useEffect(() => {
    setLang(langOfPath(window.location.pathname));
    setDark(isDark());
  }, []);

  return (
    <html lang={lang} className={cn(fontSans.variable, fontMono.variable, dark && 'dark')}>
      <body className="font-sans antialiased">
        <title>Sentinéz</title>
        <PageError {...props} lang={lang} />
      </body>
    </html>
  );
}

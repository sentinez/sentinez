'use client';

import { useEffect, useState } from 'react';

import '@sentinez/ui/globals.css';
import '@sentinez/ui/custom.css';

import { ERROR_PAGE_TEXT, ErrorPage } from '@sentinez/ui/core/error-page';
import { cn } from '@sentinez/ui/lib/utils';
import type { PageErrorProps } from '@/components/page-error';
import { LOCALE_COOKIE, defaultLocale, matchLocale, type Locale } from '@/i18n/config';
import { CONSOLE_HOME_PATH } from '@/lib/session';
import { fontMono, roboto } from './fonts';

/** As getUserLocale of the server */
function localeOf(): Locale {
  const cookie = document.cookie
    .split('; ')
    .find((c) => c.startsWith(`${LOCALE_COOKIE}=`))
    ?.split('=')[1];
  return matchLocale(cookie, navigator.languages);
}

/** An error of the root layout, which this page replaces, providers included */
export default function GlobalError({ error, retry }: PageErrorProps) {
  // read once mounted: the server render has neither
  const [locale, setLocale] = useState<Locale>(defaultLocale);
  const [dark, setDark] = useState(false);

  useEffect(() => {
    setLocale(localeOf());
    // where next-themes keeps the theme
    setDark(localStorage.getItem('theme') === 'dark');
  }, []);

  const text = ERROR_PAGE_TEXT[locale];
  return (
    <html lang={locale} className={cn(roboto.variable, fontMono.variable, dark && 'dark')}>
      <body className="font-sans antialiased">
        <title>{`${text.title} | Sentinéz`}</title>
        <ErrorPage
          text={text}
          error={error}
          onRetry={retry}
          homeHref={CONSOLE_HOME_PATH}
          className="min-h-dvh"
        />
      </body>
    </html>
  );
}

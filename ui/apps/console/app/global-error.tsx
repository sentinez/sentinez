'use client';

import { useEffect, useState } from 'react';

import '@sentinez/ui/globals.css';
import '@sentinez/ui/custom.css';

import { ErrorPage, type ErrorPageText } from '@sentinez/ui/core/error-page';
import { cn } from '@sentinez/ui/lib/utils';
import type { PageErrorProps } from '@/components/page-error';
import { LOCALE_COOKIE, defaultLocale, isLocale, type Locale } from '@/i18n/config';
import { CONSOLE_HOME_PATH } from '@/lib/session';
import { fontMono, roboto } from './fonts';

// ErrorPage of messages/*.json: the root layout, which gives the messages, is
// what failed, and importing the files would ship every message
const TEXT: Record<Locale, ErrorPageText> = {
  en: {
    title: 'Something went wrong!',
    retry: 'Try again',
    backHome: 'Back to home',
    code: 'Error code',
  },
  vi: {
    title: 'Đã xảy ra lỗi!',
    retry: 'Thử lại',
    backHome: 'Về trang chủ',
    code: 'Mã lỗi',
  },
};

/** As getUserLocale of the server: the cookie, then the browser's languages */
function localeOf(): Locale {
  const cookie = document.cookie
    .split('; ')
    .find((c) => c.startsWith(`${LOCALE_COOKIE}=`))
    ?.split('=')[1];
  const langs = navigator.languages.map((l) => l.toLowerCase().split('-')[0]);
  return [cookie, ...langs].find(isLocale) ?? defaultLocale;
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

  const text = TEXT[locale];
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

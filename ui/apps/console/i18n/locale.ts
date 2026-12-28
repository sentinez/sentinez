'use server';

import { cookies, headers } from 'next/headers';
import { LOCALE_COOKIE, isLocale, matchLocale, type Locale } from './config';

const ONE_YEAR = 60 * 60 * 24 * 365;

/** Cookie first, then the browser's Accept-Language, then the default */
export async function getUserLocale(): Promise<Locale> {
  const cookie = (await cookies()).get(LOCALE_COOKIE)?.value;
  const accepted = (await headers()).get('accept-language') ?? '';
  return matchLocale(
    cookie,
    accepted.split(',').map((part) => part.split(';')[0] ?? ''),
  );
}

export async function setUserLocale(locale: Locale) {
  if (!isLocale(locale)) return;
  (await cookies()).set(LOCALE_COOKIE, locale, { path: '/', maxAge: ONE_YEAR, sameSite: 'lax' });
}

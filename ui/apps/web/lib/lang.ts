export const LANGS = ['en', 'vi'] as const;
export type Lang = (typeof LANGS)[number];

export function isLang(v: string): v is Lang {
  return (LANGS as readonly string[]).includes(v);
}

/** The language a page can be switched to */
export function otherLang(lang: Lang): Lang {
  return lang === 'en' ? 'vi' : 'en';
}

/** The route of the home page: / in English, /vi in Vietnamese */
export function homeHref(lang: Lang): string {
  return lang === 'en' ? '/' : `/${lang}`;
}

/** The route of a docs page: /engineering/<lang>[/<slug>] */
export function docHref(lang: Lang, slug: string): string {
  return `/engineering/${lang}${slug ? `/${slug}` : ''}`;
}

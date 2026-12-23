import type { Metadata } from 'next';

import { homeHref, type Lang } from './lang';

const SITE_URL = 'https://s6z.io.vn';
const TITLE = 'Sentinéz — On Your Side';
const OG_IMAGE = `${SITE_URL}/images/sz-og.png`;

const DESCRIPTION: Record<Lang, string> = {
  en: 'Security and protection for modern applications.',
  vi: 'Bảo mật và bảo vệ cho các ứng dụng hiện đại.',
};

/** The title, description and link previews of the site */
export function siteMetadata(lang: Lang): Metadata {
  const description = DESCRIPTION[lang];
  return {
    title: TITLE,
    description,
    openGraph: {
      title: TITLE,
      description,
      url: SITE_URL + homeHref(lang),
      siteName: 'Sentinéz',
      type: 'website',
      images: [{ url: OG_IMAGE, width: 1200, height: 630, alt: TITLE }],
    },
    twitter: {
      card: 'summary_large_image',
      title: TITLE,
      description,
      images: [OG_IMAGE],
    },
  };
}

/** The same for a home page, which names its other language to search engines */
export function homeMetadata(lang: Lang): Metadata {
  return {
    ...siteMetadata(lang),
    alternates: {
      canonical: SITE_URL + homeHref(lang),
      languages: { en: SITE_URL + homeHref('en'), vi: SITE_URL + homeHref('vi') },
    },
  };
}

'use client';

import { ERROR_PAGE_TEXT, ErrorPage } from '@sentinez/ui/core/error-page';
import { homeHref, type Lang } from '@/lib/lang';

export interface PageErrorProps {
  error: unknown;
  retry: () => void;
}

/** The error of a page, in the language of the page */
export function PageError({ error, retry, lang }: PageErrorProps & { lang: Lang }) {
  return (
    <ErrorPage
      text={ERROR_PAGE_TEXT[lang]}
      error={error}
      onRetry={retry}
      homeHref={homeHref(lang)}
      className="min-h-dvh"
    />
  );
}

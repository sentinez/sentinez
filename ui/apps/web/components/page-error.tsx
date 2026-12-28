'use client';

import { ErrorPage, type ErrorPageText } from '@sentinez/ui/core/error-page';
import { homeHref, type Lang } from '@/lib/lang';

const TEXT: Record<Lang, ErrorPageText> = {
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

export interface PageErrorProps {
  error: unknown;
  retry: () => void;
}

/** The error of a page, in the language of the page */
export function PageError({ error, retry, lang }: PageErrorProps & { lang: Lang }) {
  return (
    <ErrorPage
      text={TEXT[lang]}
      error={error}
      onRetry={retry}
      homeHref={homeHref(lang)}
      className="min-h-dvh"
    />
  );
}

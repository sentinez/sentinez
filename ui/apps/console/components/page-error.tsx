'use client';

import { useLocale } from 'next-intl';

import { ERROR_PAGE_TEXT, ErrorPage } from '@sentinez/ui/core/error-page';
import { CONSOLE_HOME_PATH } from '@/lib/session';

export interface PageErrorProps {
  error: unknown;
  retry: () => void;
}

/** The error of a page, in the language of the page; `className` sets its height */
export function PageError({ error, retry, className }: PageErrorProps & { className?: string }) {
  const locale = useLocale();

  return (
    <ErrorPage
      text={ERROR_PAGE_TEXT[locale]}
      error={error}
      onRetry={retry}
      homeHref={CONSOLE_HOME_PATH}
      className={className}
    />
  );
}

/** The error of a page under a sidebar, which stays */
export function SectionError(props: PageErrorProps) {
  return <PageError {...props} className="flex-1" />;
}

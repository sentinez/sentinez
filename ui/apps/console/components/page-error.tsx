'use client';

import { useTranslations } from 'next-intl';

import { ErrorPage } from '@sentinez/ui/core/error-page';
import { CONSOLE_HOME_PATH } from '@/lib/session';

export interface PageErrorProps {
  error: unknown;
  retry: () => void;
}

/** The error of a page, in translation; `className` sets its height */
export function PageError({ error, retry, className }: PageErrorProps & { className?: string }) {
  const t = useTranslations('ErrorPage');

  return (
    <ErrorPage
      text={{
        title: t('title'),
        retry: t('retry'),
        backHome: t('backHome'),
        code: t('code'),
      }}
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

'use client';

import { PageError, type PageErrorProps } from '@/components/page-error';

export default function Error(props: PageErrorProps) {
  return <PageError {...props} className="min-h-dvh" />;
}

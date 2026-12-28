'use client';

import { usePathname } from 'next/navigation';

import { PageError, type PageErrorProps } from '@/components/page-error';
import { langOfPath } from '@/lib/lang';

export default function Error(props: PageErrorProps) {
  return <PageError {...props} lang={langOfPath(usePathname())} />;
}

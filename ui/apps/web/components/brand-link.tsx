import Link from 'next/link';
import type { ReactNode } from 'react';

import { SentinezLogo } from '@sentinez/ui/core/sentinez-logo';

import { homeHref, type Lang } from '@/lib/lang';

/** The mark and SENTINÉZ in Phudu, a link to the home page; children follow the name */
export function BrandLink({ lang, children }: { lang: Lang; children?: ReactNode }) {
  return (
    <Link href={homeHref(lang)} className="sz-logo-trigger flex items-center gap-1.5">
      <SentinezLogo full fill="currentColor" label="" className="size-6 text-(--brand)" />
      <span className="font-['Phudu',sans-serif] text-xl font-bold text-(--brand)">SENTINÉZ</span>
      {children}
    </Link>
  );
}

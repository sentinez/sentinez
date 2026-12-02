'use client';

import { useTranslations } from 'next-intl';
import { useEffect, useState } from 'react';

import { cn } from '@sentinez/ui/lib/utils';

import { NavSearch } from '@/components/nav-search';
import { RecentPages } from './recent-pages';

/**
 * The home of the console, as a search engine's: a greeting picked at random
 * and the search of every page, in the middle of the page, the pages opened
 * last under it.
 */
export default function View() {
  const t = useTranslations('Home');
  const greetings = t.raw('greetings') as string[];
  // picked on the client only, the server render would differ; under the
  // cover of TabLoading by then, so it does not flash
  const [pick, setPick] = useState<number>();

  useEffect(() => {
    setPick(Math.floor(Math.random() * greetings.length));
  }, [greetings.length]);

  return (
    // a little above the middle, as the eye expects
    <div className="flex flex-1 flex-col items-center justify-center gap-6 px-4 pb-[15vh]">
      <h1
        className={cn(
          'text-center text-2xl font-semibold tracking-tight transition-opacity sm:text-3xl',
          pick === undefined && 'opacity-0',
        )}
      >
        {/* the first one holds the line until the pick */}
        {greetings[pick ?? 0]}
      </h1>
      <div className="flex w-full max-w-2xl flex-col gap-6">
        <NavSearch className="h-12 rounded-full px-5 text-base shadow-sm" />
        <RecentPages />
      </div>
    </div>
  );
}

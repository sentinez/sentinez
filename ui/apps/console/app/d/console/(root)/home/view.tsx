'use client';

import { useTranslations } from 'next-intl';
import { useEffect, useState } from 'react';

import { cn } from '@sentinez/ui/lib/utils';

import { NavSearch } from '@/components/nav-search';
import { HomeDomains } from './home-domains';
import { RecentPages } from './recent-pages';

// A list under the search: side by side with the other one when there is room
const LIST_CLASS = 'flex w-full max-w-2xl min-w-0 flex-col gap-2 @3xl:max-w-md';

/**
 * The home of the console, as a search engine's: a greeting picked at random
 * and the search of every page, in the middle of the page, the pages opened
 * last and the domains, side by side, under it.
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
    // as much room above as below on a phone, where the lists fill the page;
    // else a little above the middle, as the eye expects
    <div className="flex flex-1 flex-col items-center justify-center gap-6 px-4 py-8 md:pb-[15vh]">
      <h1
        className={cn(
          'text-center text-2xl font-semibold tracking-tight transition-opacity sm:text-3xl',
          pick === undefined && 'opacity-0',
        )}
      >
        {/* the first one holds the line until the pick */}
        {greetings[pick ?? 0]}
      </h1>
      <div className="w-full max-w-2xl">
        <NavSearch className="h-12 rounded-full px-5 text-base shadow-sm" />
      </div>
      <div className="@container w-full">
        <div className="flex flex-col items-center gap-6 @3xl:flex-row @3xl:items-start @3xl:justify-center">
          <HomeDomains className={LIST_CLASS} />
          <RecentPages className={LIST_CLASS} />
        </div>
      </div>
    </div>
  );
}

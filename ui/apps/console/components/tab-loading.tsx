'use client';

import { type ReactNode, createContext, useContext, useEffect, useState } from 'react';
import { cn } from '@sentinez/ui/lib/utils';
import IsLoading from '@sentinez/ui/components/common/loading';
import { TAB_LOADING_MILLIS } from '@/lib/delays';
import { usePathname } from '@/lib/navigation';
import { isUnder } from '@/lib/session';

// A move into a page's own sub page (new/, [id]/) or back out of it is not a
// tab switch: those pages show their own loading.
const related = (a: string, b: string) => isUnder(a, b) || isUnder(b, a);

// The cover lifted: it fades out, but covers at once
const LIFTED =
  'pointer-events-none invisible opacity-0 transition-[opacity,visibility] duration-200 ease-out';

const CoveredContext = createContext(false);

/** Whether the page is under the cover of TabLoading, not seen yet */
export const useCovered = () => useContext(CoveredContext);

/**
 * Covers the page with the spinner for TAB_LOADING_MILLIS when the sidebar
 * tab changes (and when the sidebar layout mounts). The page renders and
 * starts fetching underneath, so the wait runs alongside the fetch instead of
 * before it: when the cover lifts, the data or the table skeleton is there.
 */
export function TabLoading({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  // The pathname whose cover has lifted; null until the first one has.
  const [settled, setSettled] = useState<string | null>(null);
  const covering = settled === null || (settled !== pathname && !related(settled, pathname));

  useEffect(() => {
    if (settled === pathname) return;
    const id = setTimeout(() => setSettled(pathname), covering ? TAB_LOADING_MILLIS : 0);
    return () => clearTimeout(id);
  }, [settled, pathname, covering]);

  return (
    <div className="relative flex flex-1 flex-col gap-4">
      <div className="contents" inert={covering}>
        <CoveredContext value={covering}>{children}</CoveredContext>
      </div>
      <div
        className={cn('absolute inset-0 z-10 overflow-hidden bg-background', !covering && LIFTED)}
      >
        {covering && <IsLoading />}
      </div>
    </div>
  );
}

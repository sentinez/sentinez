'use client';

import { useEffect } from 'react';

import { recentList } from '@/hooks/use-recent-list';
import { useTenantId } from '@/hooks/use-tenant-id';
import { SENTINEZ_RECENT_PAGES_KEY } from '@/lib/const';
import { navPageOf } from '@/lib/nav';
import { usePathname } from '@/lib/navigation';

const RECENT_MAX = 6;

const { useRecent, record } = recentList(SENTINEZ_RECENT_PAGES_KEY, RECENT_MAX);

/** The urls of the console pages the tenant opened last, the latest first. */
export const useRecentPages = useRecent;

/**
 * Records each page of the console navigation opened (not those marked
 * `recent: false`, nor a create or detail page) as the latest of the tenant.
 * Called once, by the column of every console page.
 */
export function useRecordRecentPage() {
  const pathname = usePathname();
  const [tenantId] = useTenantId();

  useEffect(() => {
    const page = navPageOf(pathname);
    if (!tenantId || !page || page.item.recent === false) return;
    record(tenantId, pathname);
  }, [pathname, tenantId]);
}

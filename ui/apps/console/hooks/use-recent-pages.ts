'use client';

import { useEffect, useMemo, useSyncExternalStore } from 'react';

import { useTenantId } from '@/hooks/use-tenant-id';
import { SENTINEZ_RECENT_PAGES_KEY } from '@/lib/const';
import { navPageOf } from '@/lib/nav';
import { usePathname } from '@/lib/navigation';
import { storageSubscriber } from '@/lib/storage-events';

const RECENT_MAX = 6;
// Fired on window when this tab records a page
const RECENT_CHANGE_EVENT = 'sentinez:recent-pages-change';

const subscribe = storageSubscriber(RECENT_CHANGE_EVENT);
const keyOf = (tenantId: string) => `${SENTINEZ_RECENT_PAGES_KEY}.${tenantId}`;

function parse(raw: string | null): string[] {
  try {
    const urls: unknown = JSON.parse(raw ?? '[]');
    return Array.isArray(urls) ? urls : [];
  } catch {
    return [];
  }
}

/** The urls of the console pages the tenant opened last, the latest first. */
export function useRecentPages(): string[] {
  const [tenantId] = useTenantId();
  // the stored string: a stable snapshot, parsed once per change
  const raw = useSyncExternalStore(
    subscribe,
    () => (tenantId ? localStorage.getItem(keyOf(tenantId)) : null),
    () => null,
  );
  return useMemo(() => parse(raw), [raw]);
}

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
    try {
      const key = keyOf(tenantId);
      const urls = parse(localStorage.getItem(key));
      if (urls[0] === pathname) return;
      const latest = [pathname, ...urls.filter((url) => url !== pathname)];
      localStorage.setItem(key, JSON.stringify(latest.slice(0, RECENT_MAX)));
      window.dispatchEvent(new Event(RECENT_CHANGE_EVENT));
    } catch {
      // storage full or blocked: the pages are not remembered
    }
  }, [pathname, tenantId]);
}

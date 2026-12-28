'use client';

import { useCallback, useMemo, useSyncExternalStore } from 'react';

import { parseStringList, storageSubscriber } from '@/lib/storage-events';

const COLLAPSED_KEY = 'sz-sidebar-collapsed';
// Fired on window when this tab folds or unfolds a tab
const COLLAPSED_CHANGE_EVENT = 'sentinez:sidebar-collapsed-change';

const subscribe = storageSubscriber(COLLAPSED_CHANGE_EVENT);

const read = () => localStorage.getItem(COLLAPSED_KEY);

function write(keys: Set<string>) {
  localStorage.setItem(COLLAPSED_KEY, JSON.stringify([...keys]));
  window.dispatchEvent(new Event(COLLAPSED_CHANGE_EVENT));
}

/**
 * The tabs of the sidebar whose sub tabs are folded, by titleKey, kept in
 * `localStorage` across the pages; none folded on the server.
 */
export function useCollapsedTabs() {
  const raw = useSyncExternalStore(subscribe, read, () => null);
  const collapsed = useMemo<ReadonlySet<string>>(() => new Set(parseStringList(raw)), [raw]);

  const toggle = useCallback((key: string) => {
    const keys = new Set(parseStringList(read()));
    if (!keys.delete(key)) keys.add(key);
    write(keys);
  }, []);
  // Unfolds a tab: the one holding the page that was opened
  const expand = useCallback((key: string) => {
    const keys = new Set(parseStringList(read()));
    if (keys.delete(key)) write(keys);
  }, []);

  return { collapsed, toggle, expand };
}

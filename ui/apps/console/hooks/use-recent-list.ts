'use client';

import { useMemo, useSyncExternalStore } from 'react';

import { useTenantId } from '@/hooks/use-tenant-id';
import { parseStringList, storageSubscriber } from '@/lib/storage-events';

/**
 * What a tenant used last in this browser, the latest first and at most `max`:
 * a list in localStorage under `<key>.<tenantId>`.
 */
export function recentList(key: string, max: number) {
  // Fired on window when this tab records a value
  const event = `${key}-change`;
  const subscribe = storageSubscriber(event);
  const keyOf = (tenantId: string) => `${key}.${tenantId}`;

  /** The values of the selected tenant */
  function useRecent(): string[] {
    const [tenantId] = useTenantId();
    // the stored string: a stable snapshot, parsed once per change
    const raw = useSyncExternalStore(
      subscribe,
      () => (tenantId ? localStorage.getItem(keyOf(tenantId)) : null),
      () => null,
    );
    return useMemo(() => parseStringList(raw), [raw]);
  }

  /** Makes value the latest of the tenant */
  function record(tenantId: string, value: string) {
    try {
      const values = parseStringList(localStorage.getItem(keyOf(tenantId)));
      if (values[0] === value) return;
      const latest = [value, ...values.filter((v) => v !== value)];
      localStorage.setItem(keyOf(tenantId), JSON.stringify(latest.slice(0, max)));
      window.dispatchEvent(new Event(event));
    } catch {
      // storage full or blocked: nothing is remembered
    }
  }

  return { useRecent, record };
}

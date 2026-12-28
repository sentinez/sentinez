'use client';

import { useEffect, useState } from 'react';
import axios from 'axios';

import type { Resource } from '@sentinez/proto/sentinez/apps/platform/v1/model';
import { usePageVisitors } from '@/app/d/console/components/use-page-visitors';
import { HOME_DOMAINS, useRecentDomains } from '@/hooks/use-recent-domains';
import { useTenantId } from '@/hooks/use-tenant-id';
import { getResource, listResources } from '@/lib/api/platform';

interface Loaded {
  tenantId: string;
  /** The domains opened last, else the first ones of the domain page */
  recent: boolean;
  resources: Resource[];
}

const NONE: Resource[] = [];

// The resources of ids; one deleted since it was opened is skipped
async function resourcesOf(ids: string[], tenantId: string, signal: AbortSignal) {
  const found = await Promise.all(ids.map((id) => getResource({ id }, { signal })));
  return found.flatMap((r) => (r?.resource?.tenantId === tenantId ? [r.resource] : []));
}

// The first domains of the domain page
async function firstDomains(tenantId: string, signal: AbortSignal) {
  const page = { index: 1, size: HOME_DOMAINS, total: false };
  const list = await listResources({ page, tenantIds: [tenantId] }, { signal });
  return list?.resources ?? [];
}

/**
 * The domains the tenant opened last in this browser, or the first ones of the
 * domain page when it opened none; `resources` is undefined while they load,
 * and the `visitors` by resource id come after them.
 */
export function useHomeDomains() {
  const [tenantId] = useTenantId();
  const ids = useRecentDomains();
  const [loaded, setLoaded] = useState<Loaded>();
  // Not those of the tenant selected before
  const current = loaded?.tenantId === tenantId ? loaded : undefined;
  const visitors = usePageVisitors(current?.resources ?? NONE);

  useEffect(() => {
    if (!tenantId) return;
    const controller = new AbortController();
    const { signal } = controller;
    const load = async () => {
      const opened = await resourcesOf(ids, tenantId, signal);
      const recent = opened.length > 0;
      const resources = recent ? opened : await firstDomains(tenantId, signal);
      if (!signal.aborted) setLoaded({ tenantId, recent, resources });
    };
    load().catch((err) => {
      if (axios.isCancel(err) || signal.aborted) return;
      console.warn('[home] domains failed:', err);
      setLoaded({ tenantId, recent: false, resources: NONE });
    });
    return () => controller.abort();
  }, [tenantId, ids]);

  return {
    resources: current?.resources,
    visitors,
    /** How many are expected while they load */
    expected: ids.length || HOME_DOMAINS,
    recent: current?.recent ?? ids.length > 0,
  };
}

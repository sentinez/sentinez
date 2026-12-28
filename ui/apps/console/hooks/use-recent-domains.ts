'use client';

import { useEffect } from 'react';

import type { Resource } from '@sentinez/proto/sentinez/apps/platform/v1/model';
import { recentList } from '@/hooks/use-recent-list';
import { SENTINEZ_RECENT_DOMAINS_KEY } from '@/lib/const';

/** The domains the home shows */
export const HOME_DOMAINS = 3;

const { useRecent, record } = recentList(SENTINEZ_RECENT_DOMAINS_KEY, HOME_DOMAINS);

/** The resource ids of the domains the tenant opened last, the latest first. */
export const useRecentDomains = useRecent;

/** Records the resource of the domain opened as the latest of its tenant. */
export function useRecordRecentDomain(resource: Resource | undefined) {
  const id = resource?.id;
  const tenantId = resource?.tenantId;
  useEffect(() => {
    if (id && tenantId) record(tenantId, id);
  }, [id, tenantId]);
}

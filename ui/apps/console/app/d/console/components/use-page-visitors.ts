'use client';

import { useEffect, useState } from 'react';
import axios from 'axios';

import type { Resource } from '@sentinez/proto/sentinez/apps/platform/v1/model';
import { bucketOf, type VisitorBucket } from '@/app/d/console/components/chart';
import { VISITORS_RESOLUTION, getUniqueVisitorHistogram } from '@/lib/api/analytic';

// The unique visitors of the last 24 hours of each resource, one bucket
// per interval of the resolution (0 without visitors, filled by the API);
// empty when the analytic API fails so the list still renders
async function visitorsOf(
  resources: Resource[],
  signal: AbortSignal,
): Promise<Map<string, VisitorBucket[]>> {
  const visitors = new Map<string, VisitorBucket[]>(resources.map((r) => [r.id, []]));
  try {
    const { points } = await getUniqueVisitorHistogram(
      {
        resolution: VISITORS_RESOLUTION,
        resourceIds: resources.map((r) => r.id),
      },
      { signal },
    );
    for (const p of points) {
      visitors.get(p.resourceId)?.push(bucketOf(p));
    }
  } catch (err) {
    if (axios.isCancel(err) || signal.aborted) throw err;
    console.warn('[visitors] unique visitors failed:', err);
  }
  return visitors;
}

/**
 * The visitors of the resources listed by a page, by resource id; a resource has none
 * until its histogram is in. Those before stay while the page is refreshed.
 */
export function usePageVisitors(resources: Resource[]) {
  const [visitors, setVisitors] = useState<Map<string, VisitorBucket[]>>();
  useEffect(() => {
    if (resources.length === 0) return;
    const controller = new AbortController();
    visitorsOf(resources, controller.signal).then(
      setVisitors,
      () => {}, // aborted: a newer page is loading
    );
    return () => controller.abort();
  }, [resources]);
  return visitors;
}

'use client';

import { useEffect, useMemo, useState } from 'react';
import { useTranslations } from 'next-intl';

import IsLoading from '@sentinez/ui/components/common/loading';
import { CaCertificateUsage, type Resource } from '@sentinez/proto/sentinez/apps/platform/v1/model';
import { listSecRateLimits, listSecRules, listSecRulesets } from '@/lib/api/security';
import { listCaCertificates } from '@/lib/api/platform';
import { listCDNRules, listTrafficRules, listWaitingRoomRules } from '@/lib/api/delivery';
import { toast } from '@/lib/toast';
import { ResourceUnavailable } from '../../../components/resource-unavailable';
import { useResource } from '@/components/resource-context';
import { FlowCanvas } from './components/flow-canvas';
import { flowOf, type FlowData } from './components/flow-status';

type Lists = Omit<FlowData, 'resource'>;

/** The request flow of the domain: which edge stages run for it */
export function OverviewView() {
  const { domain, resource, isLoading, error } = useResource();

  if (isLoading) {
    return <IsLoading />;
  }

  if (error || !resource) {
    return <ResourceUnavailable domain={domain} error={error} />;
  }

  return <ResourceFlow resource={resource} />;
}

function ResourceFlow({ resource }: { resource: Resource }) {
  const lists = useResourceLists(resource.id);
  const flow = useMemo(() => lists && flowOf({ resource, ...lists }), [resource, lists]);

  if (!flow) {
    return <IsLoading />;
  }

  return (
    <div className="animate-in fade-in duration-500">
      <FlowCanvas flow={flow} />
    </div>
  );
}

// The rules, rate limits, rulesets, CDN rules and traffic rules of a resource, all of
// them (no page),
// and the count of its server certificates: null while loading
function useResourceLists(resourceId: string): Lists | null {
  const t = useTranslations('TenantOverview');
  const [lists, setLists] = useState<Lists | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    const options = { signal: controller.signal };
    const req = { resourceIds: [resourceId] };
    void Promise.allSettled([
      listSecRules(req, options),
      listSecRateLimits(req, options),
      listSecRulesets(req, options),
      listCDNRules(req, options),
      listTrafficRules(req, options),
      listWaitingRoomRules(req, options),
      // the count only: one row, and the total
      listCaCertificates(
        {
          ...req,
          usage: CaCertificateUsage.CA_CERTIFICATE_USAGE_SERVER,
          page: { index: 1, size: 1, total: true },
        },
        options,
      ),
    ]).then(([rules, limits, rulesets, cdn, traffic, rooms, certs]) => {
      if (controller.signal.aborted) return;
      const valueOf = <T,>(r: PromiseSettledResult<T>) =>
        r.status === 'fulfilled' ? r.value : undefined;
      const next: Lists = {
        secrules: valueOf(rules)?.secrules,
        rateLimits: valueOf(limits)?.secratelimits,
        rulesets: valueOf(rulesets)?.secrulesets,
        cdnRules: valueOf(cdn)?.cdnrules,
        trafficRules: valueOf(traffic)?.trafficrules,
        waitingRooms: valueOf(rooms)?.waitingroomrules,
        serverCertificates: valueOf(certs)?.total,
      };
      if (Object.values(next).some((v) => v === undefined)) toast.error(t('loadFailed'));
      setLists(next);
    });
    return () => controller.abort();
  }, [resourceId, t]);

  return lists;
}

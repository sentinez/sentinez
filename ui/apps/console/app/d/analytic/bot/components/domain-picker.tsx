'use client';

import { useMemo, useState } from 'react';
import { useTranslations } from 'next-intl';

import type { Resource } from '@sentinez/proto/sentinez/apps/platform/v1/model';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@sentinez/ui/components/select';
import { useApi } from '@/hooks/use-api';
import { useTenantId } from '@/hooks/use-tenant-id';
import { listResources } from '@/lib/api/platform';
import { resourceKey } from '@/lib/nav';

// The most resources of a chart, as the API bounds them (QueryChartRequest)
const MAX_RESOURCES = 50;
const ALL_DOMAINS = 'all';

/** The domains of the tenant, and the one picked: all of them at first */
export function useDomainPicker() {
  const [tenantId] = useTenantId();
  const [picked, setPicked] = useState(ALL_DOMAINS);
  const { data, isLoading } = useApi(
    listResources,
    tenantId
      ? { page: { index: 1, size: MAX_RESOURCES, total: true }, tenantIds: [tenantId] }
      : null,
  );
  const resources = useMemo(() => data?.resources ?? [], [data]);
  // One of another tenant is not in the list any more
  const domain = resources.some((r) => r.id === picked) ? picked : ALL_DOMAINS;
  const resourceIds = useMemo(
    () => (domain === ALL_DOMAINS ? resources.map((r) => r.id) : [domain]),
    [domain, resources],
  );

  return {
    resources,
    /** The resources of the charts */
    resourceIds,
    domain,
    setDomain: setPicked,
    total: data?.total ?? 0,
    loading: isLoading || !tenantId,
  };
}

interface Props {
  resources: Resource[];
  domain: string;
  onChange: (domain: string) => void;
}

export function DomainSelect({ resources, domain, onChange }: Props) {
  const t = useTranslations('BotTraffic');
  return (
    <Select value={domain} onValueChange={onChange}>
      <SelectTrigger className="w-48" aria-label={t('domain')}>
        <SelectValue />
      </SelectTrigger>
      <SelectContent position="popper">
        <SelectItem value={ALL_DOMAINS}>{t('allDomains')}</SelectItem>
        {resources.map((r) => (
          <SelectItem key={r.id} value={r.id}>
            {resourceKey(r) || r.name || r.id}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

/** Tells that the charts are of the first domains only; nothing otherwise */
export function DomainsLimited({ shown, total }: { shown: number; total: number }) {
  const t = useTranslations('BotTraffic');
  if (total <= shown) return null;
  return (
    <p className="pb-4 text-xs text-muted-foreground">{t('domainsLimited', { shown, total })}</p>
  );
}

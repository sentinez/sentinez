'use client';

import { useState } from 'react';
import { useTranslations } from 'next-intl';

import IsLoading from '@sentinez/ui/components/common/loading';
import { Button } from '@sentinez/ui/components/button';
import { EventExplorer } from '@/components/event-explorer/event-explorer';
import { useSuperAdmin } from '@/hooks/use-super-admin';
import { useTenantId } from '@/hooks/use-tenant-id';
import { useAuditLogConfig } from './audit-log-config';

// The resources of the logs: all of those of the tenant
const ALL_RESOURCES: string[] = [];

// The logs of the page: those of the selected tenant, or, for a super admin,
// those of no tenant (logins, calls refused early...)
type Scope = 'tenant' | 'none';

/**
 * The audit log of the selected tenant: the calls of the control plane that
 * changed it or its resources, their histogram per result and the top
 * values of their fields. A super admin also sees the calls about no tenant.
 */
export default function View() {
  const t = useTranslations('AuditLog');
  const [tenantId] = useTenantId();
  const superAdmin = useSuperAdmin();
  const [picked, setPicked] = useState<Scope>('tenant');
  // the pick of a super admin does not hold in the tenants it switches to
  const scope: Scope = superAdmin ? picked : 'tenant';
  const config = useAuditLogConfig(scope === 'none' ? '' : tenantId);

  // Wait for the selected tenant: it is unknown while rendering on the server
  if (!tenantId) return <IsLoading />;

  const scopes = superAdmin && (
    <div role="group" aria-label={t('scope.label')} className="flex shrink-0 gap-1">
      {(['tenant', 'none'] as const).map((s) => (
        <Button
          key={s}
          size="sm"
          variant={scope === s ? 'secondary' : 'ghost'}
          aria-pressed={scope === s}
          onClick={() => setPicked(s)}
        >
          {t(`scope.${s}`)}
        </Button>
      ))}
    </div>
  );

  return <EventExplorer config={config} resourceIds={ALL_RESOURCES} actions={scopes} />;
}

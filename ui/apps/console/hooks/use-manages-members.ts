'use client';

import { useSuperAdmin } from '@/hooks/use-super-admin';
import { SENTINEZ_TENANT_ID } from '@/lib/const';

/**
 * Whether the members of the tenant may be changed from here: the super admins
 * alone change those of the tenant that runs the platform. The roles of a
 * member in any other tenant are left to the service, which refuses the call.
 */
export function useManagesMembers(tenantId: string): boolean {
  const superAdmin = useSuperAdmin();
  return tenantId !== SENTINEZ_TENANT_ID || superAdmin;
}

'use client';

import { Site } from '@sentinez/proto/sentinez/types/v1/known';

import { useLocalUser } from '@/components/user-menu';
import { SENTINEZ_TENANT_ID } from '@/lib/const';

/**
 * Whether the members of the tenant may be changed from here: the admin site
 * alone changes those of the tenant that runs the platform. The roles of a
 * member in any other tenant are left to the service, which refuses the call.
 */
export function useManagesMembers(tenantId: string): boolean {
  const { site } = useLocalUser();
  return tenantId !== SENTINEZ_TENANT_ID || site === Site.SITE_ADMIN;
}

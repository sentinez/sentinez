'use client';

import { createContext, useContext, useEffect, useState, type ReactNode } from 'react';
import axios from 'axios';
import { Site, Role } from '@sentinez/proto/sentinez/types/v1/known';

import { useLocalUser } from '@/components/user-menu';
import { listMembers } from '@/lib/api/platform';

const SuperAdminContext = createContext(false);

/**
 * Whether the signed-in user may write what belongs to no tenant (the edge
 * clusters), as the service decides it: the admin site, or a user
 * holding the super admin role in any tenant. False until known, and when
 * the memberships fail to load.
 */
export const useSuperAdmin = () => useContext(SuperAdminContext);

/** Asks it once for all the pages, above the section layouts */
export function SuperAdminProvider({ children }: { children: ReactNode }) {
  const { id, site } = useLocalUser();
  const admin = site === Site.SITE_ADMIN;
  const [member, setMember] = useState<{ id: string; superAdmin: boolean } | null>(null);

  useEffect(() => {
    if (admin || !id) return;
    const controller = new AbortController();
    listMembers({ userId: id }, { signal: controller.signal })
      .then((resp) => {
        const superAdmin = resp.members.some((m) => m.roles.includes(Role.ROLE_SUPER_ADMIN));
        setMember({ id, superAdmin });
      })
      .catch((err: unknown) => {
        if (!axios.isCancel(err)) setMember({ id, superAdmin: false });
      });
    return () => controller.abort();
  }, [admin, id]);

  // the answer of an earlier user does not hold for this one
  const superAdmin = admin || (member?.id === id && member.superAdmin);

  return <SuperAdminContext value={superAdmin}>{children}</SuperAdminContext>;
}

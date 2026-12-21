'use client';

import { useEffect, useState } from 'react';
import axios from 'axios';
import { ControlPlane, Role } from '@sentinez/proto/sentinez/types/v1/known';

import { useLocalUser } from '@/components/user-menu';
import { listMembers } from '@/lib/api/platform';

/**
 * Whether the signed-in user may write what belongs to no tenant (the edge
 * clusters), as the service decides it: the admin control plane, or a user
 * holding the super admin role in any tenant. False until known, and when
 * the memberships fail to load.
 */
export function useSuperAdmin(): boolean {
  const { id, controlPlane } = useLocalUser();
  const admin = controlPlane === ControlPlane.CONTROL_PLANE_ADMIN;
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
  return admin || (member?.id === id && member.superAdmin);
}

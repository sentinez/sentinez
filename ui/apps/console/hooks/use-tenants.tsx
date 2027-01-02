'use client';

import { createContext, useContext, useMemo, type ReactNode } from 'react';

import type { Tenant } from '@sentinez/proto/sentinez/apps/platform/v1/model';
import { useApi } from '@/hooks/use-api';
import { listTenants } from '@/lib/api/platform';

type TenantsState = {
  tenants: Tenant[];
  /** True until they are first fetched: a refresh keeps showing them */
  isLoading: boolean;
  /** Fetches them again, e.g. after one was renamed */
  refresh: () => Promise<void>;
};

const TenantsContext = createContext<TenantsState>({
  tenants: [],
  isLoading: true,
  refresh: async () => {},
});

/** The tenants of the signed-in user */
export const useTenants = () => useContext(TenantsContext);

/**
 * Fetches the tenants once, above the section layouts: the sidebar, which
 * shows them, is another one in each section.
 */
export function TenantsProvider({ children }: { children: ReactNode }) {
  const { data, isLoading, refresh } = useApi(listTenants, {});
  const value = useMemo<TenantsState>(
    () => ({
      tenants: data?.tenants ?? [],
      isLoading: isLoading && !data,
      refresh: () => refresh(),
    }),
    [data, isLoading, refresh],
  );

  return <TenantsContext value={value}>{children}</TenantsContext>;
}

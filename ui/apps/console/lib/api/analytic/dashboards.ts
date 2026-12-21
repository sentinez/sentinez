import {
  CreateDashboardRequest,
  CreateDashboardResponse,
  DeleteDashboardRequest,
  DeleteDashboardResponse,
  GetDashboardRequest,
  GetDashboardResponse,
  ListDashboardsRequest,
  ListDashboardsResponse,
  UpdateDashboardRequest,
  UpdateDashboardResponse,
} from '@sentinez/proto/sentinez/apps/analytic/v1/analytic';
import { Dashboard } from '@sentinez/proto/sentinez/apps/analytic/v1/model';
import axios from 'axios';

import { API_BASE_PATH } from '@/lib/api/base';
import { applyMask } from '@/lib/api/mask';
import { paginate } from '@/lib/api/pages';
import { dashboardStore } from '@/lib/faker/analytic/dashboards';
import { byIds, byResources } from '@/lib/faker/store';
import { SAMPLE_TENANT_ID } from '@/lib/faker/platform';
import { type ApiOptions, getJSON, withFallback } from './common';

const urlOf = (id: string) => `${API_BASE_PATH}/analytic/dashboard/${encodeURIComponent(id)}`;

// POST /analytic/dashboard
export async function createDashboard(
  req: CreateDashboardRequest,
  options?: ApiOptions,
): Promise<CreateDashboardResponse> {
  return withFallback<CreateDashboardResponse>('createDashboard', () => {
    const id = `dash_sample-${Date.now()}`;
    const { resourceId, name, description, layout } = req;
    const owner = { resourceId, tenantId: SAMPLE_TENANT_ID };
    dashboardStore.add(Dashboard.fromPartial({ id, owner, name, description, layout }));
    return { id };
  })(async () => {
    const resp = await axios.post(
      `${API_BASE_PATH}/analytic/dashboard`,
      CreateDashboardRequest.toJSON(req),
      { signal: options?.signal },
    );
    return CreateDashboardResponse.fromJSON(resp.data ?? {});
  });
}

// GET /analytic/dashboard/{id}
export async function getDashboard(
  req: GetDashboardRequest,
  options?: ApiOptions,
): Promise<GetDashboardResponse> {
  return withFallback<GetDashboardResponse>('getDashboard', () => ({
    dashboard: dashboardStore.find(req.id),
  }))(async () => {
    const resp = await axios.get(urlOf(req.id), { signal: options?.signal });
    return GetDashboardResponse.fromJSON(resp.data ?? {});
  });
}

// PUT /analytic/dashboard/{id}
export async function updateDashboard(
  req: UpdateDashboardRequest,
  options?: ApiOptions,
): Promise<UpdateDashboardResponse> {
  return withFallback<UpdateDashboardResponse>('updateDashboard', () => {
    const stored = Dashboard.fromPartial(dashboardStore.find(req.id) ?? { id: req.id });
    const { name, description, layout, updateMask } = req;
    const patch = { name, description, layout };
    const dashboard = applyMask(stored, patch, updateMask, Dashboard.fromPartial({}));
    dashboardStore.replace(req.id, dashboard);
    return { dashboard };
  })(async () => {
    const resp = await axios.put(urlOf(req.id), UpdateDashboardRequest.toJSON(req), {
      signal: options?.signal,
    });
    return UpdateDashboardResponse.fromJSON(resp.data ?? {});
  });
}

// DELETE /analytic/dashboard/{id}
export async function deleteDashboard(
  req: DeleteDashboardRequest,
  options?: ApiOptions,
): Promise<DeleteDashboardResponse> {
  return withFallback<DeleteDashboardResponse>('deleteDashboard', () => {
    dashboardStore.remove(req.id);
    return {};
  })(async () => {
    const resp = await axios.delete(urlOf(req.id), { signal: options?.signal });
    return DeleteDashboardResponse.fromJSON(resp.data ?? {});
  });
}

// GET /analytic/dashboards
export async function listDashboards(
  req: Partial<ListDashboardsRequest> = {},
  options?: ApiOptions,
): Promise<ListDashboardsResponse> {
  const full = ListDashboardsRequest.fromPartial(req);
  return withFallback<ListDashboardsResponse>('listDashboards', () => {
    const list = byResources(byIds(dashboardStore.all(), full.ids), full.resourceIds);
    return { dashboards: paginate(list, full.page), total: list.length };
  })(() =>
    getJSON(
      '/analytic/dashboards',
      full,
      { req: ListDashboardsRequest, resp: ListDashboardsResponse },
      options,
    ),
  );
}

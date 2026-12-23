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
import axios from 'axios';

import { API_BASE_PATH } from '@/lib/api/base';
import { type ApiOptions, getJSON } from './common';

const urlOf = (id: string) => `${API_BASE_PATH}/analytic/dashboard/${encodeURIComponent(id)}`;

// POST /analytic/dashboard
export async function createDashboard(
  req: CreateDashboardRequest,
  options?: ApiOptions,
): Promise<CreateDashboardResponse> {
  const resp = await axios.post(
    `${API_BASE_PATH}/analytic/dashboard`,
    CreateDashboardRequest.toJSON(req),
    { signal: options?.signal },
  );
  return CreateDashboardResponse.fromJSON(resp.data ?? {});
}

// GET /analytic/dashboard/{id}
export async function getDashboard(
  req: GetDashboardRequest,
  options?: ApiOptions,
): Promise<GetDashboardResponse> {
  const resp = await axios.get(urlOf(req.id), { signal: options?.signal });
  return GetDashboardResponse.fromJSON(resp.data ?? {});
}

// PUT /analytic/dashboard/{id}
export async function updateDashboard(
  req: UpdateDashboardRequest,
  options?: ApiOptions,
): Promise<UpdateDashboardResponse> {
  const resp = await axios.put(urlOf(req.id), UpdateDashboardRequest.toJSON(req), {
    signal: options?.signal,
  });
  return UpdateDashboardResponse.fromJSON(resp.data ?? {});
}

// DELETE /analytic/dashboard/{id}
export async function deleteDashboard(
  req: DeleteDashboardRequest,
  options?: ApiOptions,
): Promise<DeleteDashboardResponse> {
  const resp = await axios.delete(urlOf(req.id), { signal: options?.signal });
  return DeleteDashboardResponse.fromJSON(resp.data ?? {});
}

// GET /analytic/dashboards
export async function listDashboards(
  req: Partial<ListDashboardsRequest> = {},
  options?: ApiOptions,
): Promise<ListDashboardsResponse> {
  return getJSON(
    '/analytic/dashboards',
    ListDashboardsRequest.fromPartial(req),
    { req: ListDashboardsRequest, resp: ListDashboardsResponse },
    options,
  );
}

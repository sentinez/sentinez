import { TrafficRule } from '@sentinez/proto/sentinez/apps/delivery/v1/model';
import {
  CreateTrafficRuleRequest,
  CreateTrafficRuleResponse,
  DeleteTrafficRuleRequest,
  DeleteTrafficRuleResponse,
  GetTrafficRuleRequest,
  GetTrafficRuleResponse,
  ListTrafficRulesRequest,
  ListTrafficRulesResponse,
  StatusResponse,
  UpdateTrafficRuleRequest,
  UpdateTrafficRuleResponse,
} from '@sentinez/proto/sentinez/apps/delivery/v1/delivery';
import axios from 'axios';

import { API_BASE_PATH } from '@/lib/api/base';
import type { ApiOptions } from '@/lib/api/options';
import { fallbackOf } from '@/lib/api/fallback';
import { type Pages, paginate, toQuery } from '@/lib/api/pages';
import { trafficRuleStore } from '@/lib/faker/delivery';
import { byIds, byResources } from '@/lib/faker/store';

export type { Pages };

export type { ApiOptions };

const withFallback = fallbackOf('delivery');

// GET /delivery/trafficrules
export async function listTrafficRules(
  req: Partial<ListTrafficRulesRequest> = {},
  options?: ApiOptions,
): Promise<ListTrafficRulesResponse> {
  return withFallback('listTrafficRules', () => {
    const list = byResources(byIds(trafficRuleStore.all(), req.ids), req.resourceIds);
    return { trafficrules: paginate(list, req.page), total: list.length };
  })(async () => {
    const resp = await axios.get(`${API_BASE_PATH}/delivery/trafficrules`, {
      params: toQuery(ListTrafficRulesRequest.toJSON(ListTrafficRulesRequest.fromPartial(req))),
      // repeat the `ids` / `resourceIds` keys (collectionFormat: multi)
      paramsSerializer: { indexes: null },
      signal: options?.signal,
    });
    return ListTrafficRulesResponse.fromJSON(resp.data ?? {});
  });
}

// GET /delivery/trafficrule/{id}
export async function getTrafficRule(
  req: GetTrafficRuleRequest,
  options?: ApiOptions,
): Promise<GetTrafficRuleResponse> {
  return withFallback<GetTrafficRuleResponse>('getTrafficRule', () => ({
    trafficrule: trafficRuleStore.find(req.id) ?? trafficRuleStore.all()[0],
  }))(async () => {
    const endpoint = `${API_BASE_PATH}/delivery/trafficrule/${encodeURIComponent(req.id)}`;
    const resp = await axios.get(endpoint, { signal: options?.signal });
    return GetTrafficRuleResponse.fromJSON(resp.data ?? {});
  });
}

// POST /delivery/trafficrule
export async function createTrafficRule(
  req: CreateTrafficRuleRequest,
  options?: ApiOptions,
): Promise<CreateTrafficRuleResponse> {
  return withFallback('createTrafficRule', () => {
    const id = `trule_sample-${Date.now()}`;
    trafficRuleStore.add(TrafficRule.fromPartial({ ...req.trafficrule, id }));
    return { id };
  })(async () => {
    const resp = await axios.post(
      `${API_BASE_PATH}/delivery/trafficrule`,
      CreateTrafficRuleRequest.toJSON(req),
      { signal: options?.signal },
    );
    return CreateTrafficRuleResponse.fromJSON(resp.data ?? {});
  });
}

// PUT /delivery/trafficrule/{id}
export async function updateTrafficRule(
  req: UpdateTrafficRuleRequest,
  options?: ApiOptions,
): Promise<UpdateTrafficRuleResponse> {
  return withFallback<UpdateTrafficRuleResponse>('updateTrafficRule', () => {
    // The owner of a row never changes
    const owner = trafficRuleStore.find(req.id)?.owner;
    const next = TrafficRule.fromPartial({ ...req.trafficrule, id: req.id, owner });
    trafficRuleStore.replace(req.id, next);
    return { trafficrule: next };
  })(async () => {
    const resp = await axios.put(
      `${API_BASE_PATH}/delivery/trafficrule/${encodeURIComponent(req.id)}`,
      UpdateTrafficRuleRequest.toJSON(req),
      { signal: options?.signal },
    );
    return UpdateTrafficRuleResponse.fromJSON(resp.data ?? {});
  });
}

// DELETE /delivery/trafficrule/{id}
export async function deleteTrafficRule(
  req: DeleteTrafficRuleRequest,
  options?: ApiOptions,
): Promise<DeleteTrafficRuleResponse> {
  return withFallback<DeleteTrafficRuleResponse>('deleteTrafficRule', () => {
    trafficRuleStore.remove(req.id);
    return {};
  })(async () => {
    const endpoint = `${API_BASE_PATH}/delivery/trafficrule/${encodeURIComponent(req.id)}`;
    const resp = await axios.delete(endpoint, { signal: options?.signal });
    return DeleteTrafficRuleResponse.fromJSON(resp.data ?? {});
  });
}

// GET /delivery/status
export async function getTrafficStatus(options?: ApiOptions): Promise<StatusResponse> {
  return withFallback<StatusResponse>('status', () => ({ msg: 'OK' }))(async () => {
    const resp = await axios.get(`${API_BASE_PATH}/delivery/status`, { signal: options?.signal });
    return StatusResponse.fromJSON(resp.data ?? {});
  });
}

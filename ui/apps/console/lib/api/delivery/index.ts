import {
  CDNRule,
  TrafficRule,
  WaitingRoomRule,
} from '@sentinez/proto/sentinez/apps/delivery/v1/model';
import {
  CreateCDNRuleRequest,
  CreateCDNRuleResponse,
  DeleteCDNRuleRequest,
  DeleteCDNRuleResponse,
  GetCDNRuleRequest,
  GetCDNRuleResponse,
  ListCDNRulesRequest,
  ListCDNRulesResponse,
  UpdateCDNRuleRequest,
  UpdateCDNRuleResponse,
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
  CreateWaitingRoomRuleRequest,
  CreateWaitingRoomRuleResponse,
  DeleteWaitingRoomRuleRequest,
  DeleteWaitingRoomRuleResponse,
  GetWaitingRoomRuleRequest,
  GetWaitingRoomRuleResponse,
  ListWaitingRoomRulesRequest,
  ListWaitingRoomRulesResponse,
  UpdateWaitingRoomRuleRequest,
  UpdateWaitingRoomRuleResponse,
} from '@sentinez/proto/sentinez/apps/delivery/v1/delivery';
import axios from 'axios';

import { API_BASE_PATH } from '@/lib/api/base';
import type { ApiOptions } from '@/lib/api/options';
import { fallbackOf } from '@/lib/api/fallback';
import { type Pages, paginate, toQuery } from '@/lib/api/pages';
import { cdnRuleStore, trafficRuleStore, waitingRoomRuleStore } from '@/lib/faker/delivery';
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

// GET /delivery/cdnrules
export async function listCDNRules(
  req: Partial<ListCDNRulesRequest> = {},
  options?: ApiOptions,
): Promise<ListCDNRulesResponse> {
  return withFallback('listCDNRules', () => {
    const list = byResources(byIds(cdnRuleStore.all(), req.ids), req.resourceIds);
    return { cdnrules: paginate(list, req.page), total: list.length };
  })(async () => {
    const resp = await axios.get(`${API_BASE_PATH}/delivery/cdnrules`, {
      params: toQuery(ListCDNRulesRequest.toJSON(ListCDNRulesRequest.fromPartial(req))),
      // repeat the `ids` / `resourceIds` keys (collectionFormat: multi)
      paramsSerializer: { indexes: null },
      signal: options?.signal,
    });
    return ListCDNRulesResponse.fromJSON(resp.data ?? {});
  });
}

// GET /delivery/cdnrule/{id}
export async function getCDNRule(
  req: GetCDNRuleRequest,
  options?: ApiOptions,
): Promise<GetCDNRuleResponse> {
  return withFallback<GetCDNRuleResponse>('getCDNRule', () => ({
    cdnrule: cdnRuleStore.find(req.id) ?? cdnRuleStore.all()[0],
  }))(async () => {
    const endpoint = `${API_BASE_PATH}/delivery/cdnrule/${encodeURIComponent(req.id)}`;
    const resp = await axios.get(endpoint, { signal: options?.signal });
    return GetCDNRuleResponse.fromJSON(resp.data ?? {});
  });
}

// POST /delivery/cdnrule
export async function createCDNRule(
  req: CreateCDNRuleRequest,
  options?: ApiOptions,
): Promise<CreateCDNRuleResponse> {
  return withFallback('createCDNRule', () => {
    const id = `cdnr_sample-${Date.now()}`;
    cdnRuleStore.add(CDNRule.fromPartial({ ...req.cdnrule, id }));
    return { id };
  })(async () => {
    const resp = await axios.post(
      `${API_BASE_PATH}/delivery/cdnrule`,
      CreateCDNRuleRequest.toJSON(req),
      { signal: options?.signal },
    );
    return CreateCDNRuleResponse.fromJSON(resp.data ?? {});
  });
}

// PUT /delivery/cdnrule/{id}
export async function updateCDNRule(
  req: UpdateCDNRuleRequest,
  options?: ApiOptions,
): Promise<UpdateCDNRuleResponse> {
  return withFallback<UpdateCDNRuleResponse>('updateCDNRule', () => {
    // The owner of a row never changes
    const owner = cdnRuleStore.find(req.id)?.owner;
    const next = CDNRule.fromPartial({ ...req.cdnrule, id: req.id, owner });
    cdnRuleStore.replace(req.id, next);
    return { cdnrule: next };
  })(async () => {
    const resp = await axios.put(
      `${API_BASE_PATH}/delivery/cdnrule/${encodeURIComponent(req.id)}`,
      UpdateCDNRuleRequest.toJSON(req),
      { signal: options?.signal },
    );
    return UpdateCDNRuleResponse.fromJSON(resp.data ?? {});
  });
}

// DELETE /delivery/cdnrule/{id}
export async function deleteCDNRule(
  req: DeleteCDNRuleRequest,
  options?: ApiOptions,
): Promise<DeleteCDNRuleResponse> {
  return withFallback<DeleteCDNRuleResponse>('deleteCDNRule', () => {
    cdnRuleStore.remove(req.id);
    return {};
  })(async () => {
    const endpoint = `${API_BASE_PATH}/delivery/cdnrule/${encodeURIComponent(req.id)}`;
    const resp = await axios.delete(endpoint, { signal: options?.signal });
    return DeleteCDNRuleResponse.fromJSON(resp.data ?? {});
  });
}

// GET /delivery/waitingroomrules
export async function listWaitingRoomRules(
  req: Partial<ListWaitingRoomRulesRequest> = {},
  options?: ApiOptions,
): Promise<ListWaitingRoomRulesResponse> {
  return withFallback('listWaitingRoomRules', () => {
    const list = byResources(byIds(waitingRoomRuleStore.all(), req.ids), req.resourceIds);
    return { waitingroomrules: paginate(list, req.page), total: list.length };
  })(async () => {
    const resp = await axios.get(`${API_BASE_PATH}/delivery/waitingroomrules`, {
      params: toQuery(
        ListWaitingRoomRulesRequest.toJSON(ListWaitingRoomRulesRequest.fromPartial(req)),
      ),
      // repeat the `ids` / `resourceIds` keys (collectionFormat: multi)
      paramsSerializer: { indexes: null },
      signal: options?.signal,
    });
    return ListWaitingRoomRulesResponse.fromJSON(resp.data ?? {});
  });
}

// GET /delivery/waitingroomrule/{id}
export async function getWaitingRoomRule(
  req: GetWaitingRoomRuleRequest,
  options?: ApiOptions,
): Promise<GetWaitingRoomRuleResponse> {
  return withFallback<GetWaitingRoomRuleResponse>('getWaitingRoomRule', () => ({
    waitingroomrule: waitingRoomRuleStore.find(req.id) ?? waitingRoomRuleStore.all()[0],
  }))(async () => {
    const endpoint = `${API_BASE_PATH}/delivery/waitingroomrule/${encodeURIComponent(req.id)}`;
    const resp = await axios.get(endpoint, { signal: options?.signal });
    return GetWaitingRoomRuleResponse.fromJSON(resp.data ?? {});
  });
}

// POST /delivery/waitingroomrule
export async function createWaitingRoomRule(
  req: CreateWaitingRoomRuleRequest,
  options?: ApiOptions,
): Promise<CreateWaitingRoomRuleResponse> {
  return withFallback('createWaitingRoomRule', () => {
    const id = `wroom_sample-${Date.now()}`;
    waitingRoomRuleStore.add(WaitingRoomRule.fromPartial({ ...req.waitingroomrule, id }));
    return { id };
  })(async () => {
    const resp = await axios.post(
      `${API_BASE_PATH}/delivery/waitingroomrule`,
      CreateWaitingRoomRuleRequest.toJSON(req),
      { signal: options?.signal },
    );
    return CreateWaitingRoomRuleResponse.fromJSON(resp.data ?? {});
  });
}

// PUT /delivery/waitingroomrule/{id}
export async function updateWaitingRoomRule(
  req: UpdateWaitingRoomRuleRequest,
  options?: ApiOptions,
): Promise<UpdateWaitingRoomRuleResponse> {
  return withFallback<UpdateWaitingRoomRuleResponse>('updateWaitingRoomRule', () => {
    // The owner of a row never changes
    const owner = waitingRoomRuleStore.find(req.id)?.owner;
    const next = WaitingRoomRule.fromPartial({ ...req.waitingroomrule, id: req.id, owner });
    waitingRoomRuleStore.replace(req.id, next);
    return { waitingroomrule: next };
  })(async () => {
    const resp = await axios.put(
      `${API_BASE_PATH}/delivery/waitingroomrule/${encodeURIComponent(req.id)}`,
      UpdateWaitingRoomRuleRequest.toJSON(req),
      { signal: options?.signal },
    );
    return UpdateWaitingRoomRuleResponse.fromJSON(resp.data ?? {});
  });
}

// DELETE /delivery/waitingroomrule/{id}
export async function deleteWaitingRoomRule(
  req: DeleteWaitingRoomRuleRequest,
  options?: ApiOptions,
): Promise<DeleteWaitingRoomRuleResponse> {
  return withFallback<DeleteWaitingRoomRuleResponse>('deleteWaitingRoomRule', () => {
    waitingRoomRuleStore.remove(req.id);
    return {};
  })(async () => {
    const endpoint = `${API_BASE_PATH}/delivery/waitingroomrule/${encodeURIComponent(req.id)}`;
    const resp = await axios.delete(endpoint, { signal: options?.signal });
    return DeleteWaitingRoomRuleResponse.fromJSON(resp.data ?? {});
  });
}

// GET /delivery/status
export async function getTrafficStatus(options?: ApiOptions): Promise<StatusResponse> {
  return withFallback<StatusResponse>('status', () => ({ msg: 'OK' }))(async () => {
    const resp = await axios.get(`${API_BASE_PATH}/delivery/status`, { signal: options?.signal });
    return StatusResponse.fromJSON(resp.data ?? {});
  });
}

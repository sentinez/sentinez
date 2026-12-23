import {
  GetRecapRequest,
  GetRecapResponse,
  GetYearRecapRequest,
  GetYearRecapResponse,
  ListRecapsRequest,
  ListRecapsResponse,
} from '@sentinez/proto/sentinez/apps/analytic/v1/recap';
import axios from 'axios';

import { API_BASE_PATH } from '@/lib/api/base';
import { type ApiOptions, getJSON } from './common';

// GET /analytic/recaps
export async function listRecaps(
  req: Partial<ListRecapsRequest> = {},
  options?: ApiOptions,
): Promise<ListRecapsResponse> {
  return getJSON(
    '/analytic/recaps',
    ListRecapsRequest.fromPartial(req),
    { req: ListRecapsRequest, resp: ListRecapsResponse },
    options,
  );
}

// GET /analytic/recap/{id}
export async function getRecap(
  req: GetRecapRequest,
  options?: ApiOptions,
): Promise<GetRecapResponse> {
  const resp = await axios.get(`${API_BASE_PATH}/analytic/recap/${encodeURIComponent(req.id)}`, {
    signal: options?.signal,
  });
  return GetRecapResponse.fromJSON(resp.data ?? {});
}

// GET /analytic/recap/year/{year}
export async function getYearRecap(
  req: GetYearRecapRequest,
  options?: ApiOptions,
): Promise<GetYearRecapResponse> {
  return getJSON(
    `/analytic/recap/year/${req.year}`,
    req,
    { req: GetYearRecapRequest, resp: GetYearRecapResponse },
    options,
  );
}

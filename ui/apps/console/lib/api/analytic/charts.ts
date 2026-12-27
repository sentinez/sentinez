import {
  ListChartSourcesRequest,
  ListChartSourcesResponse,
  QueryChartRequest,
  QueryChartResponse,
} from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import axios from 'axios';

import { API_BASE_PATH } from '@/lib/api/base';
import { type ApiOptions, getJSON } from './common';

// GET /analytic/chart/sources
export async function listChartSources(
  req: Partial<ListChartSourcesRequest> = {},
  options?: ApiOptions,
): Promise<ListChartSourcesResponse> {
  return getJSON(
    '/analytic/chart/sources',
    ListChartSourcesRequest.fromPartial(req),
    { req: ListChartSourcesRequest, resp: ListChartSourcesResponse },
    options,
  );
}

/**
 * The charts a page asks for at once: the API computes few at a time, and those
 * waiting for their turn may time out
 */
export const MAX_RUNNING_CHARTS = 4;

// POST /analytic/chart/query
export async function queryChart(
  req: Partial<QueryChartRequest>,
  options?: ApiOptions,
): Promise<QueryChartResponse> {
  const resp = await axios.post(
    `${API_BASE_PATH}/analytic/chart/query`,
    QueryChartRequest.toJSON(QueryChartRequest.fromPartial(req as QueryChartRequest)),
    { signal: options?.signal },
  );
  return QueryChartResponse.fromJSON(resp.data ?? {});
}

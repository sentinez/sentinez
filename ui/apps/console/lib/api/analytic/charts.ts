import {
  ListChartSourcesRequest,
  ListChartSourcesResponse,
  QueryChartRequest,
  QueryChartResponse,
} from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import axios from 'axios';

import { API_BASE_PATH } from '@/lib/api/base';
import { SAMPLE_CHART_SOURCES, sampleChart } from '@/lib/faker/analytic/charts';
import { type ApiOptions, getJSON, withFallback } from './common';

// GET /analytic/chart/sources
export async function listChartSources(
  req: Partial<ListChartSourcesRequest> = {},
  options?: ApiOptions,
): Promise<ListChartSourcesResponse> {
  return getJSON(
    '/analytic/chart/sources',
    ListChartSourcesRequest.fromPartial(req),
    { req: ListChartSourcesRequest, resp: ListChartSourcesResponse },
    () => ({ sources: SAMPLE_CHART_SOURCES }),
    options,
  );
}

// POST /analytic/chart/query
export async function queryChart(
  req: Partial<QueryChartRequest>,
  options?: ApiOptions,
): Promise<QueryChartResponse> {
  return withFallback<QueryChartResponse>('queryChart', () => sampleChart(req))(async () => {
    const resp = await axios.post(
      `${API_BASE_PATH}/analytic/chart/query`,
      QueryChartRequest.toJSON(QueryChartRequest.fromPartial(req as QueryChartRequest)),
      { signal: options?.signal },
    );
    return QueryChartResponse.fromJSON(resp.data ?? {});
  });
}

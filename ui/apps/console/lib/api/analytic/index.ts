import {
  ListActivitiesRequest,
  ListActivitiesResponse,
} from '@sentinez/proto/sentinez/apps/analytic/v1/analytic';
import {
  GetUniqueVisitorHistogramRequest,
  GetUniqueVisitorHistogramResponse,
  ListVisitorsRequest,
  ListVisitorsResponse,
} from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import type { Pages } from '@/lib/api/pages';
import { type ApiOptions, getJSON } from './common';

export {
  EVENT_RETENTION_MILLIS,
  DAY_MILLIS,
  HOUR_MILLIS,
  RESOLUTIONS,
  RESOLUTION_BUCKETS,
  SECOND_MILLIS,
  VISITORS_RESOLUTION,
  bucketMillisOf,
  durationOf,
  fits,
  resolutionOfSpan,
  spanOf,
  type ApiOptions,
} from './common';
export * from './audit';
export * from './charts';
export * from './dashboards';
export * from './events';
export * from './recaps';
export type { Pages };

// GET /analytic/activities
export async function listActivities(
  req: Partial<ListActivitiesRequest> = {},
  options?: ApiOptions,
): Promise<ListActivitiesResponse> {
  return getJSON(
    '/analytic/activities',
    ListActivitiesRequest.fromPartial(req),
    { req: ListActivitiesRequest, resp: ListActivitiesResponse },
    options,
  );
}

// GET /analytic/visitors/histogram
export async function getUniqueVisitorHistogram(
  req: Partial<GetUniqueVisitorHistogramRequest> = {},
  options?: ApiOptions,
): Promise<GetUniqueVisitorHistogramResponse> {
  const full = GetUniqueVisitorHistogramRequest.fromPartial(req);
  return getJSON(
    '/analytic/visitors/histogram',
    full,
    { req: GetUniqueVisitorHistogramRequest, resp: GetUniqueVisitorHistogramResponse },
    options,
  );
}

// GET /analytic/visitors
export async function listVisitors(
  req: Partial<ListVisitorsRequest> = {},
  options?: ApiOptions,
): Promise<ListVisitorsResponse> {
  const full = ListVisitorsRequest.fromPartial(req);
  return getJSON(
    '/analytic/visitors',
    full,
    { req: ListVisitorsRequest, resp: ListVisitorsResponse },
    options,
  );
}

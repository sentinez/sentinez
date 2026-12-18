import {
  ListActivitiesRequest,
  ListActivitiesResponse,
} from '@sentinez/proto/sentinez/apps/analytic/v1/analytic';
import {
  ListChartSourcesRequest,
  ListChartSourcesResponse,
  QueryChartRequest,
  QueryChartResponse,
} from '@sentinez/proto/sentinez/apps/analytic/v1/chart';
import {
  EventKind,
  GetAuditLogHistogramRequest,
  GetAuditLogHistogramResponse,
  GetAuditLogTopValuesRequest,
  GetAuditLogTopValuesResponse,
  GetEgressLatencyRequest,
  GetEgressLatencyResponse,
  GetEventHistogramRequest,
  GetEventHistogramResponse,
  GetEventTopValuesRequest,
  GetEventTopValuesResponse,
  GetUniqueVisitorHistogramRequest,
  GetUniqueVisitorHistogramResponse,
  ListAuditLogsRequest,
  ListAuditLogsResponse,
  ListCDNRuleEventsRequest,
  ListCDNRuleEventsResponse,
  ListHttpEgressEventsRequest,
  ListHttpEgressEventsResponse,
  ListHttpIngressEventsRequest,
  ListHttpIngressEventsResponse,
  ListSecRateLimitEventsRequest,
  ListSecRateLimitEventsResponse,
  ListSecRuleEventsRequest,
  ListSecRuleEventsResponse,
  ListSecRulesetEventsRequest,
  ListSecRulesetEventsResponse,
  ListTrafficRuleEventsRequest,
  ListTrafficRuleEventsResponse,
  ListVisitorsRequest,
  ListVisitorsResponse,
  ListWaitingRoomEventsRequest,
  ListWaitingRoomEventsResponse,
} from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import type { IngressEvent } from '@sentinez/proto/sentinez/types/net/http/v1/event';
import { intervalOf } from '@/lib/api/analytic/common';
import { paginate } from '@/lib/api/pages';
import {
  sampleActivities,
  sampleResolution,
  sampleVisitorPoints,
  sampleVisitors,
} from '@/lib/faker/analytic/activity';
import * as audit from '@/lib/faker/analytic/audit';
import { SAMPLE_CHART_SOURCES, sampleChart } from '@/lib/faker/analytic/charts';
import {
  ofFilters,
  present,
  sampleCDNRuleOf,
  sampleEgressLatency,
  sampleEgressOfSelection,
  sampleHistogram,
  sampleIngressRange,
  sampleRateLimitOf,
  sampleRulesetOf,
  sampleSecRuleOf,
  sampleTopValues,
  sampleTrafficRuleOf,
  sampleWaitingRoomOf,
} from '@/lib/faker/analytic/events';
import { ofRequests } from '@/lib/faker/analytic/records';

// ---- The sample responses of the analytic API, answered by the /api proxy
// (app/api/[...path]) when the API fails: the browser gets the counted
// points, not the sample events they are counted of ----

// The codec of a request message, generated from the proto
type Codec<T> = { fromJSON(object: unknown): T };
// The codec of a response message
type Encoder<T> = { toJSON(message: T): unknown };

// An endpoint: the codec of its request (a GET query is decoded by it), and
// the JSON of its sample response to the JSON of a request
type Endpoint = { req: Codec<unknown>; answer: (json: unknown) => unknown };

const endpoint = <Req, Resp>(
  req: Codec<Req>,
  resp: Encoder<Resp>,
  sample: (req: Req) => Resp,
): Endpoint => ({ req, answer: (json) => resp.toJSON(sample(req.fromJSON(json))) });

// The rule events of kind of a page, each made of a sample request
function sampleRuleEvents<T extends { requestId: string }>(
  kind: EventKind,
  req: ListSecRuleEventsRequest,
  sampleOf: (e: IngressEvent) => T | null,
): T[] {
  return paginate(
    sampleIngressRange(req)
      .filter(ofFilters(kind, req.filters))
      .map(sampleOf)
      .filter(present)
      .filter(ofRequests(req.requestIds, (e) => e.requestId)),
    req.page,
  );
}

// The endpoint of the rule events of kind
const ruleEvents = <Req extends ListSecRuleEventsRequest, T extends { requestId: string }>(
  req: Codec<Req>,
  resp: Encoder<{ events: T[] }>,
  kind: EventKind,
  sampleOf: (e: IngressEvent) => T | null,
) => endpoint(req, resp, (r) => ({ events: sampleRuleEvents(kind, r, sampleOf) }));

// The GET endpoints, by path
const GETS: Record<string, Endpoint> = {
  '/analytic/activities': endpoint(ListActivitiesRequest, ListActivitiesResponse, (r) => {
    const list = sampleActivities(r);
    return { activities: paginate(list, r.page), total: list.length };
  }),
  '/analytic/visitors/histogram': endpoint(
    GetUniqueVisitorHistogramRequest,
    GetUniqueVisitorHistogramResponse,
    (r) => ({
      points: sampleVisitorPoints(r),
      interval: intervalOf(sampleResolution(r)),
      truncated: false,
    }),
  ),
  '/analytic/visitors': endpoint(ListVisitorsRequest, ListVisitorsResponse, (r) => ({
    visitors: sampleVisitors(r),
    interval: intervalOf(sampleResolution(r)),
    truncated: false,
  })),
  '/analytic/events/histogram': endpoint(
    GetEventHistogramRequest,
    GetEventHistogramResponse,
    (r) => ({ points: sampleHistogram(r), interval: intervalOf(r.resolution), truncated: false }),
  ),
  '/analytic/events/top-values': endpoint(
    GetEventTopValuesRequest,
    GetEventTopValuesResponse,
    sampleTopValues,
  ),
  '/analytic/events/http-ingress': endpoint(
    ListHttpIngressEventsRequest,
    ListHttpIngressEventsResponse,
    (r) => ({
      events: paginate(
        sampleIngressRange(r)
          .filter(ofFilters(EventKind.EVENT_KIND_HTTP_INGRESS, r.filters))
          .filter(ofRequests(r.requestIds, (e) => e.id)),
        r.page,
      ),
    }),
  ),
  '/analytic/events/http-egress': endpoint(
    ListHttpEgressEventsRequest,
    ListHttpEgressEventsResponse,
    (r) => ({ events: paginate(sampleEgressOfSelection(r), r.page) }),
  ),
  '/analytic/events/http-egress/latency': endpoint(
    GetEgressLatencyRequest,
    GetEgressLatencyResponse,
    sampleEgressLatency,
  ),
  '/analytic/events/secrule': ruleEvents(
    ListSecRuleEventsRequest,
    ListSecRuleEventsResponse,
    EventKind.EVENT_KIND_SECRULE,
    sampleSecRuleOf,
  ),
  '/analytic/events/secratelimit': ruleEvents(
    ListSecRateLimitEventsRequest,
    ListSecRateLimitEventsResponse,
    EventKind.EVENT_KIND_SECRATELIMIT,
    sampleRateLimitOf,
  ),
  '/analytic/events/secruleset': ruleEvents(
    ListSecRulesetEventsRequest,
    ListSecRulesetEventsResponse,
    EventKind.EVENT_KIND_SECRULESET,
    sampleRulesetOf,
  ),
  '/analytic/events/trafficrule': ruleEvents(
    ListTrafficRuleEventsRequest,
    ListTrafficRuleEventsResponse,
    EventKind.EVENT_KIND_TRAFFICRULE,
    sampleTrafficRuleOf,
  ),
  '/analytic/events/cdnrule': ruleEvents(
    ListCDNRuleEventsRequest,
    ListCDNRuleEventsResponse,
    EventKind.EVENT_KIND_CDNRULE,
    sampleCDNRuleOf,
  ),
  '/analytic/events/waitingroom': ruleEvents(
    ListWaitingRoomEventsRequest,
    ListWaitingRoomEventsResponse,
    EventKind.EVENT_KIND_WAITINGROOM,
    sampleWaitingRoomOf,
  ),
  '/analytic/audit-logs': endpoint(ListAuditLogsRequest, ListAuditLogsResponse, (r) => ({
    logs: paginate(audit.filterSample(r), r.page),
  })),
  '/analytic/audit-logs/histogram': endpoint(
    GetAuditLogHistogramRequest,
    GetAuditLogHistogramResponse,
    (r) => ({
      points: audit.sampleHistogram(r),
      interval: intervalOf(r.resolution),
      truncated: false,
    }),
  ),
  '/analytic/audit-logs/top-values': endpoint(
    GetAuditLogTopValuesRequest,
    GetAuditLogTopValuesResponse,
    audit.sampleTopValues,
  ),
  '/analytic/chart/sources': endpoint(ListChartSourcesRequest, ListChartSourcesResponse, () => ({
    sources: SAMPLE_CHART_SOURCES,
  })),
};

// The POST endpoints, by path
const POSTS: Record<string, Endpoint> = {
  '/analytic/chart/query': endpoint(QueryChartRequest, QueryChartResponse, sampleChart),
};

/**
 * The proto JSON of the query of a GET, as lib/api/pages toQuery wrote it:
 * a dotted key is a field of a nested message (page.index), a repeated key
 * an array. A key sent once is an array if the field is repeated, which the
 * codec tells: it keeps an array only for a repeated field.
 */
function fromQuery(search: URLSearchParams, codec: Codec<unknown>): Record<string, unknown> {
  const json: Record<string, unknown> = {};
  for (const key of new Set(search.keys())) {
    const values = search.getAll(key);
    const [head, ...rest] = key.split('.');
    if (!head) continue;
    if (rest.length) {
      const nested = (json[head] ??= {}) as Record<string, unknown>;
      nested[rest.join('.')] = values[0];
      continue;
    }
    json[head] = values.length > 1 || isRepeated(codec, head) ? values : values[0];
  }
  return json;
}

// Whether the field key of codec is repeated
function isRepeated(codec: Codec<unknown>, key: string): boolean {
  try {
    const decoded = codec.fromJSON({ [key]: ['0'] }) as Record<string, unknown>;
    return Array.isArray(decoded[key]);
  } catch {
    return false;
  }
}

/**
 * The proto JSON of the sample response of an analytic request, undefined if
 * no sample answers it. body is the JSON of a POST.
 */
export function sampleAnalytic(
  method: string,
  path: string,
  search: URLSearchParams,
  body: unknown,
): unknown {
  if (method === 'POST') return POSTS[path]?.answer(body ?? {});
  const get = method === 'GET' ? GETS[path] : undefined;
  return get?.answer(fromQuery(search, get.req));
}

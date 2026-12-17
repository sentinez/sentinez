import {
  EventKind,
  GetEgressLatencyRequest,
  GetEgressLatencyResponse,
  GetEventHistogramRequest,
  GetEventHistogramResponse,
  GetEventTopValuesRequest,
  GetEventTopValuesResponse,
  ListSecRulesetEventsRequest,
  ListSecRulesetEventsResponse,
  ListHttpEgressEventsRequest,
  ListHttpEgressEventsResponse,
  ListHttpIngressEventsRequest,
  ListHttpIngressEventsResponse,
  ListSecRateLimitEventsRequest,
  ListSecRateLimitEventsResponse,
  ListSecRuleEventsRequest,
  ListSecRuleEventsResponse,
  ListTrafficRuleEventsRequest,
  ListTrafficRuleEventsResponse,
  ListCDNRuleEventsRequest,
  ListCDNRuleEventsResponse,
  ListWaitingRoomEventsRequest,
  ListWaitingRoomEventsResponse,
} from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import type { IngressEvent } from '@sentinez/proto/sentinez/types/net/http/v1/event';
import { paginate } from '@/lib/api/pages';
import {
  ofFilters,
  present,
  sampleEgressLatency,
  sampleEgressOfSelection,
  sampleHistogram,
  sampleIngressRange,
  sampleCDNRuleOf,
  sampleRateLimitOf,
  sampleRulesetOf,
  sampleSecRuleOf,
  sampleTopValues,
  sampleTrafficRuleOf,
  sampleWaitingRoomOf,
} from '@/lib/faker/analytic/events';
import { ofRequests } from '@/lib/faker/analytic/records';
import { type ApiOptions, getJSON, intervalOf } from './common';

// A page of the sample rule events of kind, each made of a sample request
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

// GET /analytic/events/histogram
export async function getEventHistogram(
  req: Partial<GetEventHistogramRequest> = {},
  options?: ApiOptions,
): Promise<GetEventHistogramResponse> {
  const full = GetEventHistogramRequest.fromPartial(req);
  return getJSON(
    '/analytic/events/histogram',
    full,
    { req: GetEventHistogramRequest, resp: GetEventHistogramResponse },
    () => ({
      points: sampleHistogram(full),
      interval: intervalOf(full.resolution),
      truncated: false,
    }),
    options,
  );
}

// GET /analytic/events/top-values
export async function getEventTopValues(
  req: Partial<GetEventTopValuesRequest> = {},
  options?: ApiOptions,
): Promise<GetEventTopValuesResponse> {
  const full = GetEventTopValuesRequest.fromPartial(req);
  return getJSON(
    '/analytic/events/top-values',
    full,
    { req: GetEventTopValuesRequest, resp: GetEventTopValuesResponse },
    () => sampleTopValues(full),
    options,
  );
}

// GET /analytic/events/http-ingress
export async function listHttpIngressEvents(
  req: Partial<ListHttpIngressEventsRequest> = {},
  options?: ApiOptions,
): Promise<ListHttpIngressEventsResponse> {
  const full = ListHttpIngressEventsRequest.fromPartial(req);
  return getJSON(
    '/analytic/events/http-ingress',
    full,
    { req: ListHttpIngressEventsRequest, resp: ListHttpIngressEventsResponse },
    () => ({
      events: paginate(
        sampleIngressRange(full)
          .filter(ofFilters(EventKind.EVENT_KIND_HTTP_INGRESS, full.filters))
          .filter(ofRequests(full.requestIds, (e) => e.id)),
        full.page,
      ),
    }),
    options,
  );
}

// GET /analytic/events/http-egress
export async function listHttpEgressEvents(
  req: Partial<ListHttpEgressEventsRequest> = {},
  options?: ApiOptions,
): Promise<ListHttpEgressEventsResponse> {
  const full = ListHttpEgressEventsRequest.fromPartial(req);
  return getJSON(
    '/analytic/events/http-egress',
    full,
    { req: ListHttpEgressEventsRequest, resp: ListHttpEgressEventsResponse },
    () => ({
      events: paginate(sampleEgressOfSelection(full), full.page),
    }),
    options,
  );
}

// GET /analytic/events/http-egress/latency
export async function getEgressLatency(
  req: Partial<GetEgressLatencyRequest> = {},
  options?: ApiOptions,
): Promise<GetEgressLatencyResponse> {
  const full = GetEgressLatencyRequest.fromPartial(req);
  return getJSON(
    '/analytic/events/http-egress/latency',
    full,
    { req: GetEgressLatencyRequest, resp: GetEgressLatencyResponse },
    () => sampleEgressLatency(full),
    options,
  );
}

// GET /analytic/events/secrule
export async function listSecRuleEvents(
  req: Partial<ListSecRuleEventsRequest> = {},
  options?: ApiOptions,
): Promise<ListSecRuleEventsResponse> {
  const full = ListSecRuleEventsRequest.fromPartial(req);
  return getJSON(
    '/analytic/events/secrule',
    full,
    { req: ListSecRuleEventsRequest, resp: ListSecRuleEventsResponse },
    () => ({ events: sampleRuleEvents(EventKind.EVENT_KIND_SECRULE, full, sampleSecRuleOf) }),
    options,
  );
}

// GET /analytic/events/secratelimit
export async function listSecRateLimitEvents(
  req: Partial<ListSecRateLimitEventsRequest> = {},
  options?: ApiOptions,
): Promise<ListSecRateLimitEventsResponse> {
  const full = ListSecRateLimitEventsRequest.fromPartial(req);
  return getJSON(
    '/analytic/events/secratelimit',
    full,
    { req: ListSecRateLimitEventsRequest, resp: ListSecRateLimitEventsResponse },
    () => ({
      events: sampleRuleEvents(EventKind.EVENT_KIND_SECRATELIMIT, full, sampleRateLimitOf),
    }),
    options,
  );
}

// GET /analytic/events/secruleset
export async function listSecRulesetEvents(
  req: Partial<ListSecRulesetEventsRequest> = {},
  options?: ApiOptions,
): Promise<ListSecRulesetEventsResponse> {
  const full = ListSecRulesetEventsRequest.fromPartial(req);
  return getJSON(
    '/analytic/events/secruleset',
    full,
    { req: ListSecRulesetEventsRequest, resp: ListSecRulesetEventsResponse },
    () => ({ events: sampleRuleEvents(EventKind.EVENT_KIND_SECRULESET, full, sampleRulesetOf) }),
    options,
  );
}

// GET /analytic/events/trafficrule
export async function listTrafficRuleEvents(
  req: Partial<ListTrafficRuleEventsRequest> = {},
  options?: ApiOptions,
): Promise<ListTrafficRuleEventsResponse> {
  const full = ListTrafficRuleEventsRequest.fromPartial(req);
  return getJSON(
    '/analytic/events/trafficrule',
    full,
    { req: ListTrafficRuleEventsRequest, resp: ListTrafficRuleEventsResponse },
    () => ({
      events: sampleRuleEvents(EventKind.EVENT_KIND_TRAFFICRULE, full, sampleTrafficRuleOf),
    }),
    options,
  );
}

// GET /analytic/events/cdnrule
export async function listCDNRuleEvents(
  req: Partial<ListCDNRuleEventsRequest> = {},
  options?: ApiOptions,
): Promise<ListCDNRuleEventsResponse> {
  const full = ListCDNRuleEventsRequest.fromPartial(req);
  return getJSON(
    '/analytic/events/cdnrule',
    full,
    { req: ListCDNRuleEventsRequest, resp: ListCDNRuleEventsResponse },
    () => ({
      events: sampleRuleEvents(EventKind.EVENT_KIND_CDNRULE, full, sampleCDNRuleOf),
    }),
    options,
  );
}

// GET /analytic/events/waitingroom
export async function listWaitingRoomEvents(
  req: Partial<ListWaitingRoomEventsRequest> = {},
  options?: ApiOptions,
): Promise<ListWaitingRoomEventsResponse> {
  const full = ListWaitingRoomEventsRequest.fromPartial(req);
  return getJSON(
    '/analytic/events/waitingroom',
    full,
    { req: ListWaitingRoomEventsRequest, resp: ListWaitingRoomEventsResponse },
    () => ({
      events: sampleRuleEvents(EventKind.EVENT_KIND_WAITINGROOM, full, sampleWaitingRoomOf),
    }),
    options,
  );
}

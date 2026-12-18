import {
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
import { type ApiOptions, getJSON } from './common';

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
    options,
  );
}

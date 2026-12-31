import {
  EventKind,
  EventSelection,
  GetEgressLatencyRequest,
  GetEgressLatencyResponse,
  GetEventHistogramRequest,
  GetEventTopValuesRequest,
  GetEventTopValuesResponse,
  type HistogramPoint,
  type UpstreamLatency,
} from '@sentinez/proto/sentinez/apps/analytic/v1/event';
import { HistogramResolution } from '@sentinez/proto/sentinez/types/v1/known';
import type { SecRulesetEvent } from '@sentinez/proto/sentinez/types/security/v1/ruleset_event';
import type { EgressEvent, IngressEvent } from '@sentinez/proto/sentinez/types/net/http/v1/event';
import {
  SecurityActionType,
  RuleBehavior,
  RuleType,
  TrafficActionType,
} from '@sentinez/proto/sentinez/types/security/v1/rule';
import type { SecRuleEvent } from '@sentinez/proto/sentinez/types/security/v1/secrule_event';
import {
  CacheStatus,
  WaitingRoomOutcome,
  type CDNRuleEvent,
  type TrafficRuleEvent,
  type WaitingRoomEvent,
} from '@sentinez/proto/sentinez/types/delivery/v1/event';
import { SAMPLE_TENANT_ID } from '@/lib/faker/platform';
import {
  DAY_MILLIS,
  HOUR_MILLIS,
  MINUTE_MILLIS,
  RESOLUTION_BUCKETS,
  resolutionOfSpan,
} from '@/lib/api/analytic/common';
import {
  countPoints,
  countTopValues,
  matchesFilters,
  ofRequests,
  SAMPLE_IPS,
  sampleBuckets,
  type SampleRecord,
} from '@/lib/faker/analytic/records';
import { type SampleLevel, sampleLevel, sampleOneOf, sampleRandom } from '@/lib/faker/random';

// ---- Sample events, used as fallback when the API call fails ----
// Every kind derives from the sample requests received by the edge, so the
// pages agree: the blocked ones matched a rule, the others were proxied.

const SAMPLE_METHODS = ['GET', 'GET', 'GET', 'POST', 'GET', 'PUT', 'GET', 'DELETE'];
const SAMPLE_PATHS = [
  '/',
  '/api/products',
  '/login',
  '/static/app.js',
  '/static/logo.png',
  '/cart',
  '/wp-admin.php',
];
// The content type the origin answers a sample path with, HTML for the others
const SAMPLE_CONTENT_TYPES: Record<string, string> = {
  '/api/products': 'application/json',
  '/cart': 'application/json',
  '/static/app.js': 'application/javascript',
  '/static/logo.png': 'image/png',
};
const SAMPLE_STATUSES = [200, 200, 429, 304, 200, 404, 200, 201, 403, 500, 429, 301];
const SAMPLE_COUNTRIES = ['VN', 'US', 'SG', 'JP', 'DE'];
const SAMPLE_AGENTS = [
  'Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0 Safari/537.36',
  'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148',
  'curl/8.9.1',
  // those of the sample bots (./bots)
  'Mozilla/5.0 (compatible; SampleSearchBot/2.1; +https://example.com/searchbot)',
  'SampleAIBot/1.0 (+https://example.org/aibot)',
  'SampleUptime/1.0',
];
const SAMPLE_JA4S = [
  't13d1516h2_8daaf6152771_02713d6af862',
  't13d1517h2_8daaf6152771_b0da82dd1658',
  't13d190900_9dc949149365_97f8aa674fd9',
  't12d1209h2_d34a8e72043a_b39be8c56a14',
];
// The key exchange groups, mostly post-quantum; none for the events stored
// before the field
const SAMPLE_TLS_GROUPS = [
  'X25519MLKEM768',
  'X25519MLKEM768',
  'X25519MLKEM768',
  'X25519MLKEM768',
  'X25519MLKEM768',
  'SecP256r1MLKEM768',
  'x25519',
  'x25519',
  'secp256r1',
  '',
];
// The rules of the sample lists (faker/security, faker/delivery), which show their activity
const SAMPLE_SECRULE_IDS = ['sample-rule-4', 'sample-rule-5'];
const SAMPLE_RATELIMIT_ID = 'sample-ratelimit-2';
const SAMPLE_ADMIN_PATH = '/wp-admin.php';
// The traffic rules the sample requests match
const SAMPLE_TRAFFICRULE_IDS = {
  redirect: 'trule_old_docs',
  route: 'trule_api_beta',
  header: 'trule_sample-cache-header',
};
// The CDN rules and the waiting room the sample requests match
const SAMPLE_CDNRULE_IDS = {
  assets: 'cdnr_static',
  catalog: 'cdnr_proxy_yaml',
};
const SAMPLE_WAITINGROOM_ID = 'wroom_proxy_yaml';
// The anomaly score CRS adds per severity of a matched rule
const SEVERITY_SCORE = { critical: 5, warning: 3, notice: 2 };
// The CRS rules the sample requests match
type SampleRule = { id: number; severity: keyof typeof SEVERITY_SCORE; message: string };
const crit = (id: number, message: string): SampleRule => ({
  id,
  severity: 'critical',
  message,
});
const SAMPLE_ATTACKS: { query: string; rule: SampleRule }[] = [
  {
    query: "id=1' OR '1'='1",
    rule: crit(942100, 'SQL Injection Attack Detected via libinjection'),
  },
  {
    query: 'q=<script>alert(1)</script>',
    rule: crit(941100, 'XSS Attack Detected via libinjection'),
  },
  { query: 'file=../../etc/passwd', rule: crit(930120, 'OS File Access Attempt') },
  {
    query: 'cmd=;cat /etc/passwd',
    rule: crit(932160, 'Remote Command Execution: Unix Shell Code Found'),
  },
];
const SAMPLE_SCANNER_RULE = crit(913100, 'Found User-Agent associated with security scanner');
// Rules too weak alone to reach the inbound threshold (5): only logged
const SAMPLE_WEAK_RULES: SampleRule[] = [
  { id: 920350, severity: 'warning', message: 'Host header is a numeric IP address' },
  { id: 920300, severity: 'notice', message: 'Request Missing an Accept Header' },
  { id: 920320, severity: 'notice', message: 'Missing User Agent Header' },
];
// The anomaly score from which CRS denies a request
const SAMPLE_INBOUND_THRESHOLD = 5;

const pick = <T>(list: T[], k: number) => list[k % list.length] as T;

// A small hash of a string, to pick a sample value spread over the requests
const hashOf = (value: string) => [...value].reduce((h, c) => (h * 31 + c.charCodeAt(0)) >>> 0, 7);

// A sample time to serve a request: mostly a few milliseconds, a tail of
// slow ones
function sampleDurationMicros(random: () => number) {
  const fast = 2_000 + random() * 40_000;
  return Math.round(random() < 0.05 ? fast * (5 + random() * 40) : fast);
}

// The share of the requests of a bucket sent in its burst
const SAMPLE_BURST_SHARE = 0.2;

// When in its bucket a sample request came: a share of them in a burst of a
// minute, at burstAt (0 to 1) of the bucket, picked per resource and bucket, so the charts of narrow
// buckets show peaks; the others spread over the bucket
function sampleOffset(burstAt: number, millis: number, random: () => number) {
  const burst = Math.min(MINUTE_MILLIS, millis);
  if (random() >= SAMPLE_BURST_SHARE) return Math.floor(random() * millis);
  return Math.floor(burstAt * (millis - burst) + random() * burst);
}

// The n-th sample request of a resource in the bucket starting at time:
// its values random, but the same for the same resource, bucket and n
function sampleIngressEvent(
  resourceId: string,
  time: Date,
  millis: number,
  burstAt: number,
  n: number,
) {
  const seed = Math.floor(time.getTime() / millis) + n * 7;
  const random = sampleRandom(`${resourceId}|${time.getTime()}|${n}`);
  const oneOf = <T>(list: readonly T[]) => sampleOneOf(random, list);
  const path = oneOf(SAMPLE_PATHS);
  // The probes of the admin page carry an attack, that CRS denies
  const admin = path === SAMPLE_ADMIN_PATH;
  const agent = oneOf(SAMPLE_AGENTS);
  const ip = oneOf(SAMPLE_IPS);
  const method = oneOf(SAMPLE_METHODS);
  return {
    id: `req_SAMPLE${String(seed).padStart(10, '0')}${String(n).padStart(4, '0')}`,
    method,
    scheme: 'https',
    host: 'shop.example.com',
    path,
    queries: admin
      ? oneOf(SAMPLE_ATTACKS).query
      : random() < 0.3
        ? `q=shoes&page=${Math.floor(random() * 5) + 1}`
        : '',
    headers: `Host: shop.example.com\nAccept: */*\nUser-Agent: ${agent}\n`,
    protocol: random() < 0.5 ? 'HTTP/2.0' : 'HTTP/1.1',
    remoteAddress: `${ip}:${40000 + Math.floor(random() * 20000)}`,
    status: admin ? 403 : oneOf(SAMPLE_STATUSES),
    userAgent: agent,
    asn: 13335 + Math.floor(random() * 4),
    country: oneOf(SAMPLE_COUNTRIES),
    contentType: method === 'GET' ? '' : 'application/json',
    responseContentType: SAMPLE_CONTENT_TYPES[path] ?? 'text/html',
    timestamp: time.getTime() + sampleOffset(burstAt, millis, random),
    fingerprint: oneOf(SAMPLE_JA4S),
    clientIp: ip,
    resourceId,
    tenantId: SAMPLE_TENANT_ID,
    requestBytes: method === 'GET' ? 0 : 200 + Math.floor(random() * 4000),
    responseBytes: 500 + Math.floor(random() ** 3 * 200_000),
    durationMicros: sampleDurationMicros(random),
    tlsGroup: oneOf(SAMPLE_TLS_GROUPS),
  } satisfies IngressEvent;
}

// The traffic of the sample requests (sampleLevel)
const SAMPLE_REQUEST_LEVEL: SampleLevel = {
  quiet: 0.4,
  mean: 0.6,
  day: 0.3,
  noise: 0.4,
  burst: 2.5,
};

// NEXT_PUBLIC_SAMPLE_VOLUME multiplies the sample requests (default 10: about
// 80k a day), to try the UI on a lot of data: they are counted by the server
// (./server.ts), so it slows the sample answers of the /api proxy, not the
// browser
const SAMPLE_VOLUME = Math.max(Number(process.env.NEXT_PUBLIC_SAMPLE_VOLUME) || 10, 0.01);

// The number of sample requests of a resource in the bucket starting at
// time (sampleLevel)
function sampleRequestCount(resourceId: string, time: Date, millis: number): number {
  const level = sampleLevel(resourceId, time, SAMPLE_REQUEST_LEVEL);
  // more in a wider bucket, not in proportion: the long ranges stay light to
  // compute
  const width = Math.min(Math.sqrt(millis / MINUTE_MILLIS), 12);
  // large enough to test the layout: wide counts on the axes and in the tables
  return Math.max(1, Math.round(level * 40 * Math.max(width, 1) * SAMPLE_VOLUME));
}

// The sample requests of the buckets of a resolution, the latest first
function sampleIngressWindow(
  resolution: HistogramResolution,
  resourceIds: string[],
  to?: Date,
): IngressEvent[] {
  const { millis } = RESOLUTION_BUCKETS[resolution];
  const ids = resourceIds.length ? resourceIds : ['rsrc_sample'];
  return sampleBuckets(resolution, to)
    .flatMap((time) =>
      ids.flatMap((resourceId) => {
        const burstAt = sampleRandom(`${resourceId}|${time.getTime()}|burst`)();
        return Array.from({ length: sampleRequestCount(resourceId, time, millis) }, (_, n) =>
          sampleIngressEvent(resourceId, time, millis, burstAt, n),
        );
      }),
    )
    .sort((a, b) => b.timestamp - a.timestamp);
}

// The last window computed: the panels of a page ask for the same one
let _lastWindow: { key: string; events: IngressEvent[] } | undefined;

function cachedIngressWindow(resolution: HistogramResolution, ids: string[], to?: Date) {
  const key = `${resolution}|${ids.join(',')}|${to?.getTime() ?? ''}`;
  if (_lastWindow?.key !== key) {
    _lastWindow = { key, events: sampleIngressWindow(resolution, ids, to) };
  }
  return _lastWindow.events;
}

// RangeRequest the bounds every list and top request has
type RangeRequest = { resourceIds: string[]; from?: Date; to?: Date };

// The sample requests within a range, of the finest resolution covering it
export function sampleIngressRange(req: RangeRequest): IngressEvent[] {
  const span = (req.to ?? new Date()).getTime() - (req.from?.getTime() ?? 0);
  const resolution = resolutionOfSpan(span);
  const from = req.from?.getTime() ?? -Infinity;
  const to = req.to?.getTime() ?? Infinity;
  return cachedIngressWindow(resolution, req.resourceIds, req.to).filter(
    (e) => e.timestamp >= from && e.timestamp < to,
  );
}

// The leg of a sample request to the origin; none for a rejected one
function sampleEgressOf(e: IngressEvent): EgressEvent | null {
  if (e.status === 403 || e.status === 429) return null;
  return {
    id: e.id,
    upstream: e.path.startsWith('/api') ? 'http://10.0.0.12:8080' : 'http://10.0.0.11:3000',
    method: e.method,
    scheme: 'http',
    path: e.path,
    queries: e.queries,
    status: e.status === 500 ? 502 : e.status,
    contentType: e.responseContentType,
    contentLength: e.status === 304 ? 0 : 1024 + (e.timestamp % 50000),
    latencyMicros: 2000 + (e.timestamp % 400) * 750,
    timestamp: e.timestamp,
    resourceId: e.resourceId,
    tenantId: e.tenantId,
    protocol: e.protocol,
    headers: `X-Forwarded-Prefix: /\nX-Real-IP: ${e.clientIp}\n`,
  };
}

// The request fields a rule event repeats
const requestOf = (e: IngressEvent) => ({
  requestDomain: e.host,
  requestScheme: e.scheme,
  requestPath: e.path,
  requestQuery: e.queries,
  requestIp: e.clientIp,
  requestId: e.id,
  resourceId: e.resourceId,
  tenantId: e.tenantId,
  matchedTime: e.timestamp,
});

// The request fields a rule event is filtered and counted by
const ruleRequestFieldsOf = (e: Record<'requestIp' | 'requestDomain' | 'requestPath', string>) => ({
  request_ip: e.requestIp,
  request_domain: e.requestDomain,
  request_path: e.requestPath,
});

// The records of the rule events a sampler makes of requests: the key and
// fields of the kind, and those of the request
function ruleRecordsOf<
  T extends { matchedTime: number; resourceId: string } & Parameters<typeof ruleRequestFieldsOf>[0],
>(
  requests: IngressEvent[],
  sampleOf: (e: IngressEvent) => T | null,
  kindOf: (e: T) => Pick<SampleRecord, 'key' | 'fields'>,
): SampleRecord[] {
  return requests
    .map(sampleOf)
    .filter(present)
    .map((e) => {
      const { key, fields } = kindOf(e);
      return {
        time: e.matchedTime,
        resourceId: e.resourceId,
        key,
        fields: { ...fields, ...ruleRequestFieldsOf(e) },
      };
    });
}

// The secrule match of a sample request blocked by a secrule
export function sampleSecRuleOf(e: IngressEvent): SecRuleEvent | null {
  if (e.status !== 403 || e.path === SAMPLE_ADMIN_PATH) return null;
  const login = e.path === '/login';
  return {
    ...requestOf(e),
    id: e.id.replace('req_', 'srevt_'),
    matchedSecruleIds: [pick(SAMPLE_SECRULE_IDS, login ? 1 : 0)],
    messages: [login ? 'path prefix "/login"' : 'path prefix "/api"'],
    action: login
      ? SecurityActionType.SECURITY_ACTION_TYPE_CHALLENGE
      : SecurityActionType.SECURITY_ACTION_TYPE_BLOCK,
    ruleType: RuleType.RULE_TYPE_SECRULE,
    tags: login ? { flow: 'login' } : {},
  };
}

// The rate limit rejection of a sample request answered 429
export function sampleRateLimitOf(e: IngressEvent): SecRuleEvent | null {
  if (e.status !== 429) return null;
  return {
    ...requestOf(e),
    id: e.id.replace('req_', 'srevt_'),
    matchedSecruleIds: [SAMPLE_RATELIMIT_ID],
    messages: ['client ip over 100 requests / minute'],
    action: SecurityActionType.SECURITY_ACTION_TYPE_RATE_LIMIT,
    ruleType: RuleType.RULE_TYPE_SECRATELIMIT,
    tags: {},
  };
}

// The traffic rules a sample request matched: a redirect answered 301, the
// api routed to its origin with a header, the static files with a header
export function sampleTrafficRuleOf(e: IngressEvent): TrafficRuleEvent | null {
  const event = (action: TrafficActionType, ids: string[], messages: string[]) => ({
    ...requestOf(e),
    id: e.id.replace('req_', 'trevt_'),
    matchedTrafficruleIds: ids,
    messages,
    action,
  });
  if (e.status === 301) {
    return event(
      TrafficActionType.TRAFFIC_ACTION_TYPE_REDIRECT,
      [SAMPLE_TRAFFICRULE_IDS.redirect],
      ['status eq 301'],
    );
  }
  if (e.status === 403 || e.status === 429) return null;
  if (e.path.startsWith('/api')) {
    return event(
      TrafficActionType.TRAFFIC_ACTION_TYPE_ROUTE_TO,
      [SAMPLE_TRAFFICRULE_IDS.route, SAMPLE_TRAFFICRULE_IDS.header],
      ['path prefix "/api"', 'path prefix "/"'],
    );
  }
  if (e.path.startsWith('/static')) {
    return event(
      TrafficActionType.TRAFFIC_ACTION_TYPE_MODIFY_HEADER,
      [SAMPLE_TRAFFICRULE_IDS.header],
      ['path prefix "/static"'],
    );
  }
  return null;
}

// The CDN rule match of a sample GET: the static files and the catalog
// are cached, the answers that are not a 200 bypass the cache and 7 of 10
// of the others are hits
export function sampleCDNRuleOf(e: IngressEvent): CDNRuleEvent | null {
  if (e.method !== 'GET') return null;
  const assets = e.path.startsWith('/static');
  if (!assets && e.path !== '/api/products') return null;
  let cacheStatus = CacheStatus.CACHE_STATUS_BYPASS;
  if (e.status === 200) {
    cacheStatus =
      hashOf(e.id) % 10 < 7 ? CacheStatus.CACHE_STATUS_HIT : CacheStatus.CACHE_STATUS_MISS;
  }
  return {
    ...requestOf(e),
    id: e.id.replace('req_', 'cdevt_'),
    matchedCdnruleId: assets ? SAMPLE_CDNRULE_IDS.assets : SAMPLE_CDNRULE_IDS.catalog,
    message: assets ? 'Static assets' : 'Catalog',
    cacheStatus,
    responseStatus: e.status,
  };
}

// The waiting room visit of a sample request of the cart: a new ticket
// admitted at once, or a visitor on the waiting page
export function sampleWaitingRoomOf(e: IngressEvent): WaitingRoomEvent | null {
  if (e.method !== 'GET' || e.path !== '/cart') return null;
  const h = hashOf(e.id);
  const queued = h % 10 < 6;
  return {
    ...requestOf(e),
    id: e.id.replace('req_', 'wrevt_'),
    matchedWaitingroomId: SAMPLE_WAITINGROOM_ID,
    message: 'Flash sale',
    outcome: queued
      ? WaitingRoomOutcome.WAITING_ROOM_OUTCOME_QUEUED
      : WaitingRoomOutcome.WAITING_ROOM_OUTCOME_ADMITTED,
    position: queued ? (h % 200) + 1 : 0,
    ticket: (h % 5000) + 1,
  };
}

// The CRS rules a sample request matches: an attack on the admin page,
// with the scanner rule for curl, and now and then a weak rule alone on
// another request it lets through
function sampleRulesOf(e: IngressEvent): SampleRule[] {
  if (e.path === SAMPLE_ADMIN_PATH) {
    const attack = SAMPLE_ATTACKS.find((a) => a.query === e.queries);
    const rules = attack ? [attack.rule] : [];
    if (e.userAgent.startsWith('curl/')) rules.push(SAMPLE_SCANNER_RULE);
    return rules;
  }
  if (e.status === 403 || e.status === 429 || e.timestamp % 5 !== 0) return [];
  return [pick(SAMPLE_WEAK_RULES, hashOf(e.id))];
}

// The ruleset match of a sample request: denied over the threshold, else
// only logged
export function sampleRulesetOf(e: IngressEvent): SecRulesetEvent | null {
  const rules = sampleRulesOf(e);
  if (rules.length === 0) return null;
  const totalScore = rules.reduce((total, r) => total + SEVERITY_SCORE[r.severity], 0);
  return {
    ...requestOf(e),
    id: e.id.replace('req_', 'rsevt_'),
    matchedRuleIds: rules.map((r) => r.id),
    severities: rules.map((r) => r.severity),
    messages: rules.map((r) => r.message),
    totalScore,
    ruleType: RuleType.RULE_TYPE_SECRULESET,
    behavior:
      totalScore >= SAMPLE_INBOUND_THRESHOLD
        ? RuleBehavior.RULE_BEHAVIOR_DENY
        : RuleBehavior.RULE_BEHAVIOR_LOG,
  };
}

export const present = <T>(v: T | null): v is T => v !== null;

// Whether the event of kind of a sample request holds the field filters
export const ofFilters = (kind: EventKind, filters: string[]) => (e: IngressEvent) => {
  if (filters.length === 0) return true;
  const [record] = sampleRecordsOf(kind, [e]);
  return record !== undefined && matchesFilters(record, filters);
};

// The sample egress events of a selection: its range, field filters and
// requests, as the egress list and latency select them
export const sampleEgressOfSelection = (sel: EventSelection): EgressEvent[] =>
  sampleIngressRange(sel)
    .filter(ofFilters(EventKind.EVENT_KIND_HTTP_EGRESS, sel.filters))
    .map(sampleEgressOf)
    .filter(present)
    .filter(ofRequests(sel.requestIds, (e) => e.id));

// What a sample request and its response took on the network: their packets,
// and the headers of those and of HTTP
function sampleBandwidthOf(e: IngressEvent): SampleRecord {
  const packetsIn = 2 + Math.ceil(e.requestBytes / 1400);
  const packetsOut = 1 + Math.ceil(e.responseBytes / 1400);
  return {
    time: e.timestamp,
    resourceId: e.resourceId,
    key: 0,
    fields: { protocol: e.protocol.startsWith('HTTP/3') ? 'quic' : 'tcp' },
    measures: {
      bytes_in: e.requestBytes + packetsIn * 52 + 900,
      bytes_out: e.responseBytes + packetsOut * 52 + 400,
      packets_in: packetsIn,
      packets_out: packetsOut,
    },
  };
}

// The records of the events of kind derived from the sample requests, the
// fields named as the API names them, in the order of a top without any
export function sampleRecordsOf(kind: EventKind, requests: IngressEvent[]): SampleRecord[] {
  switch (kind) {
    case EventKind.EVENT_KIND_HTTP_INGRESS:
      return requests.map((e) => ({
        time: e.timestamp,
        resourceId: e.resourceId,
        key: e.status,
        fields: {
          method: e.method,
          status: String(e.status),
          host: e.host,
          client_ip: e.clientIp,
          country: e.country,
          protocol: e.protocol,
          path: e.path,
          user_agent: e.userAgent,
          fingerprint: e.fingerprint,
          response_content_type: e.responseContentType,
          tls_group: e.tlsGroup,
        },
        measures: {
          duration_micros: e.durationMicros,
          request_bytes: e.requestBytes,
          response_bytes: e.responseBytes,
        },
      }));
    case EventKind.EVENT_KIND_HTTP_EGRESS:
      return requests
        .map(sampleEgressOf)
        .filter(present)
        .map((e) => ({
          time: e.timestamp,
          resourceId: e.resourceId,
          key: e.status,
          fields: {
            upstream: e.upstream,
            status: String(e.status),
            method: e.method,
            path: e.path,
            content_type: e.contentType,
            protocol: e.protocol,
          },
          measures: { latency_micros: e.latencyMicros, content_length: e.contentLength },
        }));
    case EventKind.EVENT_KIND_SECRULE:
    case EventKind.EVENT_KIND_SECRATELIMIT:
      return requests
        .map(kind === EventKind.EVENT_KIND_SECRULE ? sampleSecRuleOf : sampleRateLimitOf)
        .filter(present)
        .map((e) => ({
          time: e.matchedTime,
          resourceId: e.resourceId,
          key: e.action,
          fields: {
            matched_secrule_ids: e.matchedSecruleIds,
            action: String(e.action),
            ...ruleRequestFieldsOf(e),
          },
        }));
    case EventKind.EVENT_KIND_SECRULESET:
      return requests
        .map(sampleRulesetOf)
        .filter(present)
        .map((e) => ({
          time: e.matchedTime,
          resourceId: e.resourceId,
          key: e.behavior,
          fields: {
            matched_rule_ids: e.matchedRuleIds.map(String),
            severities: e.severities,
            behavior: String(e.behavior),
            total_score: String(e.totalScore),
            ...ruleRequestFieldsOf(e),
          },
          measures: { total_score: e.totalScore },
        }));
    case EventKind.EVENT_KIND_TRAFFICRULE:
      return requests
        .map(sampleTrafficRuleOf)
        .filter(present)
        .map((e) => ({
          time: e.matchedTime,
          resourceId: e.resourceId,
          key: e.action,
          fields: {
            matched_trafficrule_ids: e.matchedTrafficruleIds,
            action: String(e.action),
            ...ruleRequestFieldsOf(e),
          },
        }));
    case EventKind.EVENT_KIND_CDNRULE:
      return ruleRecordsOf(requests, sampleCDNRuleOf, (e) => ({
        key: e.cacheStatus,
        fields: {
          matched_cdnrule_id: e.matchedCdnruleId,
          cache_status: String(e.cacheStatus),
        },
      }));
    case EventKind.EVENT_KIND_WAITINGROOM:
      return ruleRecordsOf(requests, sampleWaitingRoomOf, (e) => ({
        key: e.outcome,
        fields: {
          matched_waitingroom_id: e.matchedWaitingroomId,
          outcome: String(e.outcome),
        },
      }));
    case EventKind.EVENT_KIND_BANDWIDTH:
      return requests.map(sampleBandwidthOf);
    default:
      return [];
  }
}

// The sample histogram of kind, one point per bucket and resource at least
export function sampleHistogram(req: GetEventHistogramRequest): HistogramPoint[] {
  const { millis } = RESOLUTION_BUCKETS[req.resolution];
  const ids = req.resourceIds.length ? req.resourceIds : ['rsrc_sample'];
  // The events of the requests and filters only, as the API counts them
  const requests = sampleIngressWindow(req.resolution, ids, req.to).filter(
    ofRequests(req.requestIds, (e) => e.id),
  );
  const records = sampleRecordsOf(req.kind, requests).filter((r) => matchesFilters(r, req.filters));
  return countPoints(sampleBuckets(req.resolution, req.to), ids, records, millis);
}

// The sample top values, the way the API counts them: the hour before `to`
// without `from`, the empty values left out, an event once per element
export function sampleTopValues(req: GetEventTopValuesRequest): GetEventTopValuesResponse {
  const to = req.to ?? new Date();
  const from = req.from ?? new Date(to.getTime() - HOUR_MILLIS);
  const requests = sampleIngressRange({ resourceIds: req.resourceIds, from, to }).filter(
    ofRequests(req.requestIds, (e) => e.id),
  );
  const records = sampleRecordsOf(req.kind, requests).filter((r) => matchesFilters(r, req.filters));
  return countTopValues(records, req.fields, req.limit);
}

// The latency of the sample requests proxied to an upstream
function sampleLatencyOf(upstream: string, micros: number[]): UpstreamLatency {
  const sum = micros.reduce((total, m) => total + m, 0);
  const max = micros.reduce((most, m) => Math.max(most, m), 0);
  return {
    upstream,
    total: micros.length,
    avgMicros: Math.round(sum / micros.length),
    maxMicros: max,
  };
}

// The sample latency per upstream of the requests of the selection, the
// last 24 hours up to its end without a start
export function sampleEgressLatency(req: GetEgressLatencyRequest): GetEgressLatencyResponse {
  const selection = EventSelection.fromPartial(req.selection ?? {});
  const to = selection.to ?? new Date();
  const from = selection.from ?? new Date(to.getTime() - DAY_MILLIS);
  const byUpstream = new Map<string, number[]>();
  sampleEgressOfSelection({ ...selection, from, to }).forEach((e) => {
    const micros = byUpstream.get(e.upstream) ?? [];
    micros.push(e.latencyMicros);
    byUpstream.set(e.upstream, micros);
  });
  const upstreams = [...byUpstream]
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([upstream, micros]) => sampleLatencyOf(upstream, micros));
  return { upstreams, from, to };
}

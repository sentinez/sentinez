import { CacheStatus, WaitingRoomOutcome } from '@sentinez/proto/sentinez/types/delivery/v1/event';
import {
  RuleBehavior,
  SecurityActionType,
  TrafficActionType,
} from '@sentinez/proto/sentinez/types/security/v1/rule';
import { SERIES_COLORS } from '@/lib/chart';
import { headerLinesOf } from '@/lib/type/edge';

// StatusClass the class of an HTTP status, a series of the histogram of
// the requests
export type StatusClass = 's2xx' | 's3xx' | 's4xx' | 's5xx' | 'other';

export const STATUS_CLASSES: StatusClass[] = ['s2xx', 's3xx', 's4xx', 's5xx', 'other'];

// The color of each class: success, redirect, client error, server error.
// The Tailwind palette of the theme globals.css imports, as its variables
// (Tailwind keeps those named in the sources), not copies of their values
export const STATUS_COLORS: Record<StatusClass, string> = {
  s2xx: 'var(--color-emerald-500)',
  s3xx: 'var(--color-sky-500)',
  s4xx: 'var(--color-amber-500)',
  s5xx: 'var(--color-red-500)',
  other: 'var(--color-zinc-400)',
};

// The values of the key of each kind of events drawn as a series, and their
// colors: in the histogram of the logs and in the charts

export const SECRULE_ACTION_COLORS = [
  [SecurityActionType.SECURITY_ACTION_TYPE_BLOCK, STATUS_COLORS.s5xx],
  [SecurityActionType.SECURITY_ACTION_TYPE_CHALLENGE, STATUS_COLORS.s4xx],
  [SecurityActionType.SECURITY_ACTION_TYPE_SET_TAG, STATUS_COLORS.s3xx],
  [SecurityActionType.SECURITY_ACTION_TYPE_LOG, STATUS_COLORS.s2xx],
] as const;

export const RATE_LIMIT_ACTION_COLORS = [
  [SecurityActionType.SECURITY_ACTION_TYPE_RATE_LIMIT, STATUS_COLORS.s4xx],
] as const;

export const BEHAVIOR_COLORS = {
  [RuleBehavior.RULE_BEHAVIOR_DENY]: STATUS_COLORS.s5xx,
  [RuleBehavior.RULE_BEHAVIOR_ALLOW]: STATUS_COLORS.s2xx,
  [RuleBehavior.RULE_BEHAVIOR_LOG]: STATUS_COLORS.s4xx,
} as const;

// A redirect is a 3xx answer of the edge
export const TRAFFIC_ACTION_COLORS = [
  [TrafficActionType.TRAFFIC_ACTION_TYPE_REDIRECT, STATUS_COLORS.s3xx],
  [TrafficActionType.TRAFFIC_ACTION_TYPE_ROUTE_TO, SERIES_COLORS[1]],
  [TrafficActionType.TRAFFIC_ACTION_TYPE_MODIFY_HEADER, SERIES_COLORS[6]],
] as const;

// A hit is served by the edge, a miss is stored, a bypass cannot be
export const CACHE_STATUS_COLORS = [
  [CacheStatus.CACHE_STATUS_HIT, STATUS_COLORS.s2xx],
  [CacheStatus.CACHE_STATUS_MISS, STATUS_COLORS.s4xx],
  [CacheStatus.CACHE_STATUS_BYPASS, STATUS_COLORS.s3xx],
] as const;

// The visitors let in, the ones kept waiting
export const OUTCOME_COLORS = [
  [WaitingRoomOutcome.WAITING_ROOM_OUTCOME_ADMITTED, STATUS_COLORS.s2xx],
  [WaitingRoomOutcome.WAITING_ROOM_OUTCOME_QUEUED, STATUS_COLORS.s4xx],
] as const;

// KeyExchange what the key exchange group of a request is; its values sort in
// the order they are stacked, the post-quantum share on the axis
export type KeyExchange = 'MLKEM' | 'classical' | 'unknown';

export const KEY_EXCHANGE_COLORS: Readonly<Record<KeyExchange, string>> = {
  MLKEM: STATUS_COLORS.s2xx,
  classical: STATUS_COLORS.s4xx,
  unknown: STATUS_COLORS.other,
};

// The key exchange of a TLS group, by its IANA name: that of every
// post-quantum one holds MLKEM. Unknown without a group: no TLS, or an event
// stored before the field.
export function keyExchangeOf(group: string): KeyExchange {
  if (!group) return 'unknown';
  return group.includes('MLKEM') ? 'MLKEM' : 'classical';
}

// The color of each HTTP method, those of Swagger UI, in the Tailwind palette
// of the theme like STATUS_COLORS
export const METHOD_COLORS: Readonly<Record<string, string>> = {
  GET: 'var(--color-blue-500)',
  POST: 'var(--color-green-500)',
  PUT: 'var(--color-orange-500)',
  DELETE: 'var(--color-red-500)',
  PATCH: 'var(--color-teal-500)',
  HEAD: 'var(--color-violet-500)',
  OPTIONS: 'var(--color-indigo-700)',
};

// The class of a status, `other` for the informational and invalid ones
export function statusClassOf(status: number): StatusClass {
  if (status >= 200 && status < 300) return 's2xx';
  if (status >= 300 && status < 400) return 's3xx';
  if (status >= 400 && status < 500) return 's4xx';
  if (status >= 500 && status < 600) return 's5xx';
  return 'other';
}

// The headers of an event, sent as "Key: value" lines
export function headerPairsOf(headers: string): [string, string][] {
  return headerLinesOf(headers).map((h) => [h.name, h.value]);
}

// The query params of an event, sent as the raw query string
export function queryParamsOf(queries: string): [string, string][] {
  try {
    return [...new URLSearchParams(queries).entries()];
  } catch {
    return queries ? [[queries, '']] : [];
  }
}

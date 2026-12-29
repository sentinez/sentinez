import { Notification } from '@sentinez/proto/sentinez/apps/comms/v1/model';
import {
  ListNotificationsRequest,
  ListNotificationsResponse,
  MarkNotificationsReadRequest,
  MarkNotificationsReadResponse,
} from '@sentinez/proto/sentinez/apps/comms/v1/comms';
import axios from 'axios';

import { API_BASE_PATH, authorization } from '@/lib/api/base';
import type { ApiOptions } from '@/lib/api/options';
import { fallbackOf } from '@/lib/api/fallback';
import { paginate, toQuery } from '@/lib/api/pages';
import { markSampleRead, notificationStore, sampleUnread } from '@/lib/faker/comms';
import { byIds, byTenants } from '@/lib/faker/store';

export type { ApiOptions };

const withFallback = fallbackOf('comms');

// GET /comms/notifications
export async function listNotifications(
  req: Partial<ListNotificationsRequest> = {},
  options?: ApiOptions,
): Promise<ListNotificationsResponse> {
  return withFallback('listNotifications', () => {
    const list = byTenants(byIds(notificationStore.all(), req.ids), req.tenantIds);
    return {
      notifications: paginate(list, req.page),
      total: list.length,
      unread: sampleUnread(list),
    };
  })(async () => {
    const resp = await axios.get(`${API_BASE_PATH}/comms/notifications`, {
      params: toQuery(ListNotificationsRequest.toJSON(ListNotificationsRequest.fromPartial(req))),
      // repeat the `ids` / `tenantIds` keys (collectionFormat: multi)
      paramsSerializer: { indexes: null },
      signal: options?.signal,
    });
    return ListNotificationsResponse.fromJSON(resp.data ?? {});
  });
}

// POST /comms/notifications/read: marks read, for the signed-in user, the
// notifications stored so far of its tenants (of req.tenantIds when set)
export async function markNotificationsRead(
  req: Partial<MarkNotificationsReadRequest> = {},
  options?: ApiOptions,
): Promise<MarkNotificationsReadResponse> {
  return withFallback('markNotificationsRead', () => {
    markSampleRead();
    return {};
  })(async () => {
    const resp = await axios.post(
      `${API_BASE_PATH}/comms/notifications/read`,
      MarkNotificationsReadRequest.toJSON(MarkNotificationsReadRequest.fromPartial(req)),
      { signal: options?.signal },
    );
    return MarkNotificationsReadResponse.fromJSON(resp.data ?? {});
  });
}

// GET /comms/notifications/stream: the server-sent events of the
// apiserver (internal/defaults.SSEPath), served beside the REST routes
const STREAM_PATH = `${API_BASE_PATH}/comms/notifications/stream`;

/** A notification stream refused or cut by the server: its HTTP status */
export class StreamError extends Error {
  constructor(readonly status: number) {
    super(`notification stream: HTTP ${status}`);
  }
}

export interface StreamOptions extends ApiOptions {
  /** The tenants of the notifications, among those of the user; all without */
  tenantIds?: string[];
  /** Called once the stream is open (authorized) */
  onOpen?: () => void;
}

/**
 * Streams the notifications of the tenants of the signed-in user (of
 * options.tenantIds among them when set), published from now on, to
 * onNotification: resolves when the server ends the stream, rejects with a
 * StreamError when it refuses it. Abort with options.signal.
 *
 * fetch, not EventSource: the stream needs the Authorization header.
 */
export async function streamNotifications(
  onNotification: (n: Notification) => void,
  options?: StreamOptions,
): Promise<void> {
  const headers: HeadersInit = { Accept: 'text/event-stream' };
  const auth = authorization();
  if (auth) headers.Authorization = auth;

  const query = new URLSearchParams(options?.tenantIds?.map((id) => ['tenantIds', id]));
  const resp = await fetch(query.size ? `${STREAM_PATH}?${query}` : STREAM_PATH, {
    headers,
    signal: options?.signal,
    cache: 'no-store',
  });
  if (!resp.ok || !resp.body) throw new StreamError(resp.status);
  options?.onOpen?.();

  for await (const event of serverSentEvents(resp.body)) {
    if (event.event !== 'notification') continue;
    onNotification(Notification.fromJSON(JSON.parse(event.data)));
  }
}

interface ServerSentEvent {
  event: string;
  data: string;
}

/**
 * The events of a text/event-stream body: blocks of `field: value` lines
 * ended by a blank line; comments (`: ping`) and blocks without data are
 * skipped. The apiserver ends its lines with LF only.
 */
async function* serverSentEvents(body: ReadableStream<Uint8Array>) {
  const reader = body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';
  try {
    for (;;) {
      const { value, done } = await reader.read();
      if (done) return;
      // stream: a character split between two chunks is kept for the next
      buffer += decoder.decode(value, { stream: true });
      let end: number;
      while ((end = buffer.indexOf('\n\n')) >= 0) {
        const event = parseEvent(buffer.slice(0, end));
        buffer = buffer.slice(end + 2);
        if (event) yield event;
      }
    }
  } finally {
    reader.releaseLock();
  }
}

function parseEvent(block: string): ServerSentEvent | undefined {
  let event = 'message';
  const data: string[] = [];
  for (const line of block.split('\n')) {
    if (line.startsWith(':')) continue;
    const colon = line.indexOf(':');
    const field = colon < 0 ? line : line.slice(0, colon);
    const value = colon < 0 ? '' : line.slice(colon + 1).replace(/^ /, '');
    if (field === 'event') event = value;
    else if (field === 'data') data.push(value);
  }
  return data.length ? { event, data: data.join('\n') } : undefined;
}

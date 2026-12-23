import { NextRequest } from 'next/server';

// Server-only upstream API (not exposed to the browser).
const API_BASE_PATH = (
  process.env.API_BASE_PATH || 'http://sentinez.gateway.apiserver:8080'
).replace(/\/+$/, '');

// With sample responses (lib/api/fallback), the proxy answers the calls of the
// analytic pages the API fails with the samples of lib/faker/analytic/server:
// they are made and counted here, so the browser gets the points of a chart,
// not the events
const USE_SAMPLE = process.env.NEXT_PUBLIC_USE_SAMPLE === 'true';

// The paths of the analytic pages: the analytic API, and the bots of security
const SAMPLED_PATH = /^(analytic\/|security\/bots?(\/|$))/;

export const dynamic = 'force-dynamic';

// Hop-by-hop headers (RFC 9110 §7.6.1) plus ones fetch/undici must set itself.
const HOP_BY_HOP = [
  'connection',
  'keep-alive',
  'proxy-authenticate',
  'proxy-authorization',
  'proxy-connection',
  'te',
  'trailer',
  'transfer-encoding',
  'upgrade',
];
const STRIP_REQUEST = [...HOP_BY_HOP, 'host', 'content-length', 'accept-encoding'];
// fetch transparently decompresses the body, so the original encoding/length no longer apply.
const STRIP_RESPONSE = [...HOP_BY_HOP, 'content-encoding', 'content-length'];

type RouteContext = { params: Promise<{ path: string[] }> };

async function proxy(req: NextRequest, { params }: RouteContext) {
  const { path } = await params;
  const target = `${API_BASE_PATH}/${path.map(encodeURIComponent).join('/')}${req.nextUrl.search}`;

  const headers = new Headers(req.headers);
  STRIP_REQUEST.forEach((h) => headers.delete(h));
  headers.set('x-forwarded-host', req.headers.get('host') ?? '');
  headers.set('x-forwarded-proto', req.nextUrl.protocol.replace(/:$/, ''));

  const hasBody = req.method !== 'GET' && req.method !== 'HEAD';
  // Buffered so upstream gets a Content-Length; API payloads are small.
  const body = hasBody ? await req.arrayBuffer() : undefined;
  const sample = () => sampleOf(req, path, body);

  let upstream: Response;
  try {
    upstream = await fetch(target, {
      method: req.method,
      headers,
      body,
      redirect: 'manual',
      signal: req.signal,
      cache: 'no-store',
    });
  } catch (err) {
    if (req.signal.aborted) return new Response(null, { status: 499 });
    const sampled = await sample();
    if (sampled) return sampled;
    console.error(`[api proxy] ${req.method} ${target}:`, err);
    return Response.json({ msg: 'upstream unavailable' }, { status: 502 });
  }
  if (!upstream.ok) {
    const sampled = await sample();
    if (sampled) {
      await upstream.body?.cancel();
      return sampled;
    }
  }

  const resHeaders = new Headers(upstream.headers);
  STRIP_RESPONSE.forEach((h) => resHeaders.delete(h));

  return new Response(upstream.body, {
    status: upstream.status,
    statusText: upstream.statusText,
    headers: resHeaders,
  });
}

// The sample response of a request of the analytic pages, null if none answers it or
// samples are off; the samples are loaded only then
async function sampleOf(
  req: NextRequest,
  path: string[],
  body: ArrayBuffer | undefined,
): Promise<Response | null> {
  if (!USE_SAMPLE || !SAMPLED_PATH.test(path.join('/'))) return null;
  const { sampleAnalytic } = await import('@/lib/faker/analytic/server');
  try {
    const json = body?.byteLength ? JSON.parse(new TextDecoder().decode(body)) : undefined;
    const sampled = sampleAnalytic(req.method, path, req.nextUrl.searchParams, json);
    return sampled === undefined ? null : Response.json(sampled);
  } catch (err) {
    console.error(`[api proxy] sample ${req.method} /${path.join('/')}:`, err);
    return null;
  }
}

export {
  proxy as GET,
  proxy as POST,
  proxy as PUT,
  proxy as PATCH,
  proxy as DELETE,
  proxy as HEAD,
  proxy as OPTIONS,
};

import type {
  SecRateLimit,
  SecRule,
  SecRuleset,
} from '@sentinez/proto/sentinez/apps/security/v1/model';
import type { Resource } from '@sentinez/proto/sentinez/apps/console/v1/model';
import type { TrafficRule } from '@sentinez/proto/sentinez/apps/delivery/v1/model';
import { ProxyProtocol, TlsMode } from '@sentinez/proto/sentinez/dmz/edge/v1/setting';
import { EngineMode } from '@sentinez/proto/sentinez/types/security/v1/ruleset_setting';
import { Status } from '@sentinez/proto/sentinez/types/v1/known';
import { schemeOf } from '@/lib/type/edge';
import { CRS_VERSIONS, isManagedProvider, modeOf } from '@/lib/type/security';
import type messages from '@/messages/en.json';

type Messages = (typeof messages)['TenantOverview'];

/**
 * The stages a request goes through on the edge, in order: the network
 * layers (XDP, TLS), then the HTTP chain of internal/sentinezhttp/handlers/handlers.go,
 * then the origin
 */
export type StageId =
  | 'client'
  | 'xdp'
  | 'tls'
  | 'caching'
  | 'ratelimit'
  | 'waitingroom'
  | 'secrule'
  | 'ruleset'
  | 'trafficrule'
  | 'router'
  | 'upstream';

/**
 * How a stage stands for the resource:
 * - active: configured and run;
 * - inactive: run, but nothing of the resource enables it;
 * - warning: configured, but the edge does not run it as is;
 * - always: runs for every request, nothing to configure;
 * - yamlOnly: configured in the proxy.yaml of the edge only, not from the console;
 * - unsupported: not wired yet;
 * - unknown: its configuration could not be loaded
 */
export type StageState =
  'active' | 'inactive' | 'warning' | 'always' | 'yamlOnly' | 'unsupported' | 'unknown';

/** A key of `TenantOverview.summary`, with its values */
export type Summary = {
  key: keyof Messages['summary'];
  values?: Record<string, string | number>;
};

/** A key of `TenantOverview.links` and the route (under the domain) it opens */
export type StageLink = { key: keyof Messages['links']; path: string };

/** The states the legend explains */
export type LegendState = keyof Messages['legend'];

export type Stage = {
  id: StageId;
  state: StageState;
  /** A description of `TenantOverview.descriptions` in place of the stage's own */
  description?: keyof Messages['descriptions'];
  summary?: Summary;
  links: StageLink[];
  /** What the stage may answer instead of passing the request on */
  exits?: string;
  /** The stage takes the Lua hooks of `---@stage` (scripting/internal/hooks) */
  hooks?: boolean;
  /** Upstream servers, for the origin */
  servers?: string[];
  /** A TLS passthrough skips the stage: the HTTP chain never runs */
  bypassed?: boolean;
};

/**
 * What the console knows of the resource; a list (or the count of the
 * server certificates) is undefined when it could not be loaded
 */
export type FlowData = {
  resource: Resource;
  secrules?: SecRule[];
  rateLimits?: SecRateLimit[];
  rulesets?: SecRuleset[];
  trafficRules?: TrafficRule[];
  serverCertificates?: number;
};

export type Flow = {
  stages: Stage[];
  /** TLS passthrough: the edge pipes TLS to the origin, the HTTP chain never runs */
  passthrough: boolean;
};

const SETTING_PATH = 'tenant/setting';

// The stages of the HTTP chain, which a TLS passthrough skips
const CHAIN: ReadonlySet<StageId> = new Set([
  'caching',
  'ratelimit',
  'waitingroom',
  'secrule',
  'ruleset',
  'trafficrule',
  'router',
]);

// The event log page (under analytic/logs) of the stages that write events
const LOGS: Partial<Record<StageId, string>> = {
  client: 'ingress',
  ratelimit: 'sec-rate-limit',
  secrule: 'sec-rule',
  ruleset: 'sec-ruleset',
  upstream: 'egress',
};

/** The stages of a request to the resource, and whether each is on */
export function flowOf(data: FlowData): Flow {
  const { resource } = data;
  const passthrough = resource.tlsMode === TlsMode.TLS_MODE_PASSTHROUGH;
  const stages: Stage[] = [
    { id: 'client', state: 'always', links: [] },
    { id: 'xdp', state: 'unsupported', links: [] },
    tlsStage(data.serverCertificates),
    { id: 'caching', state: 'yamlOnly', links: [], exits: 'HIT', hooks: true },
    ruleStage('ratelimit', 'security/sec-rate-limit', '429', data.rateLimits),
    waitingRoomStage(resource),
    ruleStage('secrule', 'security/sec-rule', '403 · challenge', data.secrules),
    rulesetStage(data.rulesets),
    ruleStage('trafficrule', 'delivery/traffic-rule', '301 · 302 · 307 · 308', data.trafficRules),
    routerStage(resource),
    upstreamStage(resource),
  ];
  return {
    stages: stages.map((stage) => ({
      ...withLogs(stage),
      bypassed: passthrough && CHAIN.has(stage.id),
    })),
    passthrough,
  };
}

// A stage with the link to its event logs last, when it writes events
function withLogs(stage: Stage): Stage {
  const logs = LOGS[stage.id];
  if (!logs) return stage;
  return { ...stage, links: [...stage.links, { key: 'logs', path: `analytic/logs/${logs}` }] };
}

// TLS: the server certificates of the resource the edge picks from, else
// its own certificate files
function tlsStage(count?: number): Stage {
  const links: StageLink[] = [
    { key: 'tls', path: SETTING_PATH },
    { key: 'certificates', path: 'tenant/ca-certificates' },
  ];
  if (count === undefined) return { id: 'tls', state: 'unknown', links };
  return {
    id: 'tls',
    state: 'active',
    summary: count ? { key: 'tlsCerts', values: { count } } : { key: 'tlsDefaultCert' },
    links,
  };
}

// A stage of rows matched per request (secrules, rate limits): on with
// one active row
function ruleStage(id: StageId, path: string, exits: string, rows?: { status: Status }[]): Stage {
  const base = { id, links: [{ key: 'configure' as const, path }], exits, hooks: true };
  if (!rows) return { ...base, state: 'unknown' };
  const active = rows.filter((r) => r.status === Status.STATUS_ACTIVE).length;
  return {
    ...base,
    state: active ? 'active' : 'inactive',
    summary: { key: 'rules', values: { active, total: rows.length } },
  };
}

// The ruleset: the first row by id (internal/sentinezhttp/memory/central.go), run when
// active, of the OWASP provider (the edge does not load the managed one),
// with its engine on and a CRS version it embeds (internal/sentinezhttp/memory/secrulesets)
function rulesetStage(rulesets?: SecRuleset[]): Stage {
  const ruleset = rulesets && [...rulesets].sort((a, b) => a.id.localeCompare(b.id))[0];
  const setting = ruleset?.setting;
  const managed = isManagedProvider(setting?.provider);
  const path = ruleset
    ? `security/sec-ruleset/${encodeURIComponent(ruleset.id)}`
    : 'security/sec-ruleset';
  const stageOf = (state: StageState, summary?: Summary): Stage => ({
    id: 'ruleset',
    state,
    description: ruleset && (managed ? 'rulesetManaged' : 'rulesetOwasp'),
    summary,
    links: [{ key: 'configure', path }],
    exits: '403',
    hooks: true,
  });

  if (!rulesets) return stageOf('unknown');
  if (!ruleset) return stageOf('inactive', { key: 'noRuleset' });
  const mode = modeOf(setting);
  const on =
    setting?.status === Status.STATUS_ACTIVE &&
    (mode === EngineMode.ENGINE_MODE_ON || mode === EngineMode.ENGINE_MODE_DETECTION_ONLY);
  if (!on) return stageOf('inactive', { key: 'rulesetOff', values: { name: ruleset.name } });
  if (managed) return stageOf('warning', { key: 'managedNotRun' });
  const version = CRS_VERSIONS.find((v) => v.value === setting.crs?.version)?.label;
  if (!version) return stageOf('warning', { key: 'crsNoVersion' });
  return stageOf('active', {
    key: mode === EngineMode.ENGINE_MODE_ON ? 'crsBlock' : 'crsDetect',
    values: { version, paranoia: setting.crs?.paranoiaLevel || 1 },
  });
}

// The waiting room of the resource: on when active
function waitingRoomStage(resource: Resource): Stage {
  const room = resource.waitingRoom;
  const on = room?.status === Status.STATUS_ACTIVE;
  return {
    id: 'waitingroom',
    state: on ? 'active' : 'inactive',
    summary: on ? { key: 'roomMax', values: { count: room.maxConcurrent } } : { key: 'roomOff' },
    links: [{ key: 'configure', path: 'delivery/waiting-room' }],
    exits: '200',
    hooks: true,
  };
}

// The router: the locations that proxy somewhere
function routerStage(resource: Resource): Stage {
  const routes = resource.locations.filter((l) => l.proxyPass.length > 0).length;
  return {
    id: 'router',
    state: routes ? 'active' : 'warning',
    summary: { key: 'routes', values: { count: routes } },
    links: [{ key: 'routing', path: SETTING_PATH }],
    exits: '404 · 502',
    hooks: true,
  };
}

// The origin: the servers of every location, with the scheme the TLS mode
// forces (TERMINATE: http, REENCRYPT and PASSTHROUGH: https), else their own
function upstreamStage(resource: Resource): Stage {
  const servers = new Set<string>();
  for (const location of resource.locations) {
    for (const upstream of location.proxyPass) {
      if (upstream.server)
        servers.add(`${upstreamScheme(resource.tlsMode, upstream.protocol)}://${upstream.server}`);
    }
  }
  return {
    id: 'upstream',
    state: servers.size ? 'active' : 'warning',
    // the servers themselves are listed: the summary only says there are none
    summary: servers.size ? undefined : { key: 'noUpstream' },
    links: [{ key: 'routing', path: SETTING_PATH }],
    servers: [...servers],
  };
}

function upstreamScheme(mode: TlsMode, protocol: ProxyProtocol): string {
  if (mode === TlsMode.TLS_MODE_TERMINATE) return 'http';
  if (mode === TlsMode.TLS_MODE_REENCRYPT || mode === TlsMode.TLS_MODE_PASSTHROUGH) return 'https';
  return schemeOf(protocol);
}

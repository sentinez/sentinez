// The edge topology: the edge clusters (of no tenant: every signed-in user
// reads them, only a super admin writes them) and the steering of the
// domains to them, served by the console service under /console/edge. The
// calls take and answer the view types of lib/type/edges: the proto enums
// are mapped here only. With NEXT_PUBLIC_USE_SAMPLE=true a failed read
// answers the sample of lib/faker/edges.
import {
  DomainRoute as DomainRouteMessage,
  EdgeCluster as EdgeClusterMessage,
  EdgeClusterStatus,
  EdgeRegion,
  RouteTarget as RouteTargetMessage,
  SteeringPolicy as SteeringPolicyMessage,
} from '@sentinez/proto/sentinez/apps/platform/v1/model';
import {
  CreateEdgeClusterRequest,
  CreateEdgeClusterResponse,
  DeleteDomainRouteRequest,
  ListDomainRouteRequest,
  ListDomainRouteResponse as ListDomainRouteMessage,
  ListEdgeClusterRequest,
  ListEdgeClusterResponse as ListEdgeClusterMessage,
  ListEdgeNodeRequest,
  ListEdgeNodeResponse,
  OpenEdgeShellRequest,
  OpenEdgeShellResponse,
  SetDomainRouteRequest,
} from '@sentinez/proto/sentinez/apps/platform/v1/platform';
import axios from 'axios';

import { API_BASE_PATH } from '@/lib/api/base';
import { fallbackOf } from '@/lib/api/fallback';
import type { ApiOptions } from '@/lib/api/options';
import { toQuery } from '@/lib/api/pages';
import { SAMPLE_CLUSTERS, SAMPLE_NODES, sampleRouteOf } from '@/lib/faker/edges';
import { resourceStore } from '@/lib/faker/platform';
import type {
  ClusterStatus,
  DomainRoute,
  EdgeCluster,
  Region,
  RouteTarget,
  SteeringPolicy,
} from '@/lib/type/edges';

export type ListEdgeClusterResponse = { clusters: EdgeCluster[] };
export type ListDomainRouteResponse = { routes: DomainRoute[] };

const withFallback = fallbackOf('edges');
const BASE = `${API_BASE_PATH}/platform/edge`;

// GET /console/edge/clusters
export async function listEdgeClusters(
  req: Partial<ListEdgeClusterRequest> = {},
  options?: ApiOptions,
): Promise<ListEdgeClusterResponse> {
  return withFallback<ListEdgeClusterResponse>('listEdgeClusters', () => ({
    clusters: SAMPLE_CLUSTERS,
  }))(async () => {
    const resp = await axios.get(`${BASE}/clusters`, {
      params: toQuery(ListEdgeClusterRequest.toJSON(ListEdgeClusterRequest.fromPartial(req))),
      signal: options?.signal,
    });
    const { clusters } = ListEdgeClusterMessage.fromJSON(resp.data ?? {});
    return { clusters: clusters.flatMap(clusterOf) };
  });
}

// GET /console/edge/routes?resourceIds= : every route the caller may read
// without resourceIds
export async function listDomainRoutes(
  req: { resourceIds: string[] },
  options?: ApiOptions,
): Promise<ListDomainRouteResponse> {
  return withFallback<ListDomainRouteResponse>('listDomainRoutes', () => ({
    routes: (req.resourceIds.length > 0
      ? req.resourceIds
      : resourceStore.all().map((r) => r.id)
    ).map((id, i) => sampleRouteOf(id, i)),
  }))(async () => {
    const resp = await axios.get(`${BASE}/routes`, {
      params: toQuery(ListDomainRouteRequest.toJSON(ListDomainRouteRequest.fromPartial(req))),
      // repeated fields as ?resourceIds=a&resourceIds=b
      paramsSerializer: { indexes: null },
      signal: options?.signal,
    });
    const { routes } = ListDomainRouteMessage.fromJSON(resp.data ?? {});
    return { routes: routes.flatMap(routeOf) };
  });
}

// POST /console/edge/cluster (super admin): the cluster created
export async function createEdgeCluster(
  cluster: Omit<EdgeCluster, 'id'>,
  options?: ApiOptions,
): Promise<EdgeCluster | undefined> {
  const req = CreateEdgeClusterRequest.fromPartial({
    cluster: {
      ...cluster,
      region: REGIONS[cluster.region],
      status: STATUSES[cluster.status],
    },
  });
  const resp = await axios.post(`${BASE}/cluster`, CreateEdgeClusterRequest.toJSON(req), {
    signal: options?.signal,
  });
  const created = CreateEdgeClusterResponse.fromJSON(resp.data ?? {}).cluster;
  return created && clusterOf(created)[0];
}

// PUT /console/edge/route (super admin): replaces the route of the domain
export async function setDomainRoute(route: DomainRoute, options?: ApiOptions): Promise<void> {
  const req = SetDomainRouteRequest.fromPartial({
    resourceId: route.resourceId,
    policy: POLICIES[route.policy],
    targets: route.targets,
  });
  await axios.put(`${BASE}/route`, SetDomainRouteRequest.toJSON(req), {
    signal: options?.signal,
  });
}

// DELETE /console/edge/route?resourceId= (super admin)
export async function deleteDomainRoute(
  req: DeleteDomainRouteRequest,
  options?: ApiOptions,
): Promise<void> {
  await axios.delete(`${BASE}/route`, {
    params: toQuery(DeleteDomainRouteRequest.toJSON(req)),
    signal: options?.signal,
  });
}

// GET /platform/edge/nodes (super admin): the running edges
export async function listEdgeNodes(
  req: ListEdgeNodeRequest,
  options?: ApiOptions,
): Promise<ListEdgeNodeResponse> {
  return withFallback<ListEdgeNodeResponse>('listEdgeNodes', () => ({
    nodes: SAMPLE_NODES,
  }))(async () => {
    const resp = await axios.get(`${BASE}/nodes`, {
      params: ListEdgeNodeRequest.toJSON(req),
      signal: options?.signal,
    });
    return ListEdgeNodeResponse.fromJSON(resp.data ?? {});
  });
}

// POST /platform/edge/shell (super admin): the WebSocket of a new shell, and
// the ticket to open it with (lib/edge-shell)
export async function openEdgeShell(
  req: OpenEdgeShellRequest,
  options?: ApiOptions,
): Promise<OpenEdgeShellResponse> {
  const resp = await axios.post(`${BASE}/shell`, OpenEdgeShellRequest.toJSON(req), {
    signal: options?.signal,
  });
  return OpenEdgeShellResponse.fromJSON(resp.data ?? {});
}

// The proto enum of each view value, and back
const REGIONS: Record<Region, EdgeRegion> = {
  na: EdgeRegion.EDGE_REGION_NA,
  eu: EdgeRegion.EDGE_REGION_EU,
  apac: EdgeRegion.EDGE_REGION_APAC,
};
const STATUSES: Record<ClusterStatus, EdgeClusterStatus> = {
  healthy: EdgeClusterStatus.EDGE_CLUSTER_STATUS_HEALTHY,
  degraded: EdgeClusterStatus.EDGE_CLUSTER_STATUS_DEGRADED,
  down: EdgeClusterStatus.EDGE_CLUSTER_STATUS_DOWN,
};
const POLICIES: Record<SteeringPolicy, SteeringPolicyMessage> = {
  geo: SteeringPolicyMessage.STEERING_POLICY_GEO,
  latency: SteeringPolicyMessage.STEERING_POLICY_LATENCY,
  weighted: SteeringPolicyMessage.STEERING_POLICY_WEIGHTED,
  failover: SteeringPolicyMessage.STEERING_POLICY_FAILOVER,
};

const inverse = <K extends string, V extends number>(map: Record<K, V>) =>
  new Map(Object.entries(map).map(([k, v]) => [v as V, k as K]));
const REGION_OF = inverse(REGIONS);
const STATUS_OF = inverse(STATUSES);
const POLICY_OF = inverse(POLICIES);

// The view of a cluster; none for a cluster of no region the page knows.
// A cluster of no known status shows healthy, as the service creates it.
function clusterOf(c: EdgeClusterMessage): EdgeCluster[] {
  const region = REGION_OF.get(c.region);
  if (!region) return [];
  return [
    {
      id: c.id,
      name: c.name,
      region,
      city: c.city,
      country: c.country,
      status: STATUS_OF.get(c.status) ?? 'healthy',
      nodes: c.nodes,
      anycast: c.anycast,
    },
  ];
}

// The view of a route; none for a policy the page does not know
function routeOf(r: DomainRouteMessage): DomainRoute[] {
  const policy = POLICY_OF.get(r.policy);
  if (!policy || !r.owner?.resourceId) return [];
  return [{ resourceId: r.owner.resourceId, policy, targets: r.targets.map(targetOf) }];
}

// The view of a target: its weight or priority only when set
function targetOf(t: RouteTargetMessage): RouteTarget {
  return {
    clusterId: t.clusterId,
    ...(t.weight ? { weight: t.weight } : {}),
    ...(t.priority ? { priority: t.priority } : {}),
  };
}

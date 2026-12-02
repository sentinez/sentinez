// The edge topology of a tenant: its edge clusters and the steering of its
// domains. TODO(backend): no service serves them yet; both calls answer the
// sample of lib/faker/edges until the REST endpoints exist
// (GET /edge/clusters, GET /edge/routes?resourceIds=), which will take
// ApiOptions like the other clients.
import { SAMPLE_CLUSTERS, sampleRouteOf } from '@/lib/faker/edges';
import type { DomainRoute, EdgeCluster } from '@/lib/type/edges';

export type ListEdgeClusterResponse = { clusters: EdgeCluster[] };
export type ListDomainRouteResponse = { routes: DomainRoute[] };

// GET /edge/clusters (planned)
export async function listEdgeClusters(): Promise<ListEdgeClusterResponse | null> {
  return { clusters: SAMPLE_CLUSTERS };
}

// GET /edge/routes?resourceIds= (planned)
export async function listDomainRoutes(req: {
  resourceIds: string[];
}): Promise<ListDomainRouteResponse | null> {
  return { routes: req.resourceIds.map((id, i) => sampleRouteOf(id, i)) };
}

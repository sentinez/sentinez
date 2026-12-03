// The edge topology of a tenant: its edge clusters and how DNS steers each
// domain to them. The view types of the page: lib/api/edges maps the proto
// messages of the console service (EdgeCluster, DomainRoute) to them.

/** The regions edge clusters are grouped by, west to east */
export const REGIONS = ['na', 'eu', 'apac'] as const;
export type Region = (typeof REGIONS)[number];

/** The health of a cluster: down takes no traffic, DNS steers around it */
export const CLUSTER_STATUSES = ['healthy', 'degraded', 'down'] as const;
export type ClusterStatus = (typeof CLUSTER_STATUSES)[number];

/** A cluster of edge nodes at one location */
export type EdgeCluster = {
  id: string;
  name: string;
  region: Region;
  city: string;
  /** ISO 3166-1 alpha-2 */
  country: string;
  status: ClusterStatus;
  /** The edge nodes of the cluster */
  nodes: number;
  /** The addresses DNS answers for the cluster */
  anycast: string[];
};

/**
 * How DNS picks the cluster of a query:
 * - geo: the cluster of the client's region;
 * - latency: the nearest healthy cluster, by measured latency;
 * - weighted: a cluster at random, by the weights of the targets;
 * - failover: the healthy target of the lowest priority
 */
export const STEERING_POLICIES = ['geo', 'latency', 'weighted', 'failover'] as const;
export type SteeringPolicy = (typeof STEERING_POLICIES)[number];

/** A cluster a domain may be steered to */
export type RouteTarget = {
  clusterId: string;
  /** weighted: the share of the queries, in percent */
  weight?: number;
  /** failover: 1 the primary, then the backups in order */
  priority?: number;
};

/** The steering of a domain (a tenant resource) to the edge clusters */
export type DomainRoute = {
  resourceId: string;
  policy: SteeringPolicy;
  targets: RouteTarget[];
};

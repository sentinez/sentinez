import {
  STEERING_POLICIES,
  type DomainRoute,
  type EdgeCluster,
  type RouteTarget,
  type SteeringPolicy,
} from '@/lib/type/edges';
import { sampleRandom } from '@/lib/faker/random';
import type { EdgeNode } from '@sentinez/proto/sentinez/apps/platform/v1/platform';

// The sample edge clusters, two per region; the addresses are of the
// documentation ranges (RFC 5737, RFC 3849)
export const SAMPLE_CLUSTERS: EdgeCluster[] = [
  {
    id: 'ecl_iad',
    name: 'us-east-1',
    region: 'na',
    city: 'Ashburn',
    country: 'US',
    status: 'healthy',
    nodes: 12,
    anycast: ['203.0.113.10', '2001:db8:10::1'],
  },
  {
    id: 'ecl_pdx',
    name: 'us-west-2',
    region: 'na',
    city: 'Portland',
    country: 'US',
    status: 'healthy',
    nodes: 8,
    anycast: ['203.0.113.20'],
  },
  {
    id: 'ecl_fra',
    name: 'eu-central-1',
    region: 'eu',
    city: 'Frankfurt',
    country: 'DE',
    status: 'healthy',
    nodes: 10,
    anycast: ['198.51.100.10', '2001:db8:20::1'],
  },
  {
    id: 'ecl_ams',
    name: 'eu-west-1',
    region: 'eu',
    city: 'Amsterdam',
    country: 'NL',
    status: 'degraded',
    nodes: 6,
    anycast: ['198.51.100.20'],
  },
  {
    id: 'ecl_sin',
    name: 'ap-southeast-1',
    region: 'apac',
    city: 'Singapore',
    country: 'SG',
    status: 'healthy',
    nodes: 14,
    anycast: ['192.0.2.10', '2001:db8:30::1'],
  },
  {
    id: 'ecl_nrt',
    name: 'ap-northeast-1',
    region: 'apac',
    city: 'Tokyo',
    country: 'JP',
    status: 'down',
    nodes: 4,
    anycast: ['192.0.2.20'],
  },
];

// The sample running edges; their shell is the one of lib/faker/edge-shell
export const SAMPLE_NODES: EdgeNode[] = [
  { name: 'edge-fra-01', zone: 'FRA', ready: true, address: '198.51.100.11' },
  { name: 'edge-fra-02', zone: 'FRA', ready: true, address: '198.51.100.12' },
  { name: 'edge-iad-01', zone: 'IAD', ready: true, address: '203.0.113.11' },
  { name: 'edge-iad-02', zone: 'IAD', ready: false, address: '203.0.113.12' },
  { name: 'edge-sgn-01', zone: 'SGN', ready: true, address: '192.0.2.11' },
  { name: 'edge-sgn-02', zone: 'SGN', ready: true, address: '192.0.2.12' },
  { name: 'edge-sgn-03', zone: 'SGN', ready: true, address: '2001:db8:30::13' },
];

// The geo targets: one cluster per region
const GEO_TARGETS: RouteTarget[] = SAMPLE_CLUSTERS.filter(
  (c, i, all) => all.findIndex((o) => o.region === c.region) === i,
).map((c) => ({ clusterId: c.id }));

// The sample steering of a domain, the same for the same resource: a policy
// by its place (so the four show), targets drawn from its id
export function sampleRouteOf(resourceId: string, index: number): DomainRoute {
  const random = sampleRandom(`route:${resourceId}`);
  const policy: SteeringPolicy = STEERING_POLICIES[index % STEERING_POLICIES.length]!;
  // the clusters in a random order
  const clusters = SAMPLE_CLUSTERS.map((c) => ({ id: c.id, key: random() }))
    .sort((a, b) => a.key - b.key)
    .map((c) => c.id);
  return { resourceId, policy, targets: targetsOf(policy, clusters, random) };
}

function targetsOf(
  policy: SteeringPolicy,
  clusters: string[],
  random: () => number,
): RouteTarget[] {
  switch (policy) {
    case 'geo':
      return GEO_TARGETS;
    case 'latency':
      return clusters.slice(0, 2 + Math.floor(random() * 3)).map((clusterId) => ({ clusterId }));
    case 'weighted': {
      const first = 10 * (5 + Math.floor(random() * 4));
      return [
        { clusterId: clusters[0]!, weight: first },
        { clusterId: clusters[1]!, weight: 100 - first },
      ];
    }
    case 'failover':
      return clusters
        .slice(0, 2 + Math.floor(random() * 2))
        .map((clusterId, i) => ({ clusterId, priority: i + 1 }));
  }
}

import type { CSSProperties } from 'react';
import { MarkerType, type Edge, type Node, type XYPosition } from '@xyflow/react';

import type { Resource } from '@sentinez/proto/sentinez/apps/platform/v1/model';
import {
  REGIONS,
  type DomainRoute,
  type EdgeCluster,
  type Region,
  type RouteTarget,
} from '@/lib/type/edges';

/**
 * The card of the tenant on the left: its header (its name, the toggle),
 * and once opened its domains: the search, a row per domain of the page, a
 * footer (the pager) when there are pages
 */
export const DOMAINS = { width: 288, header: 52, search: 44, row: 36, footer: 44 } as const;
const DOMAINS_ID = 'domains';
/** The handle of the header of the card: the edges of the closed card */
export const TENANT_HANDLE = 'tenant';
// The clusters: cards down the right, in a frame per region
const CLUSTER_WIDTH = 264;
const CLUSTER_HEIGHT = 88;
const CLUSTER_GAP = 12;
const REGION_PAD = 12;
const REGION_TITLE = 32;
const REGION_GAP = 20;
// Between the domains and the frames: room for the edges and their labels
const COLUMN_GAP = 400;
// How far the frames may spread their gaps (see layoutOf)
const MAX_SPREAD = 4;

/** The side of a card an edge leaves or enters by: the ids of its handles */
type Side = 'left' | 'right';

/** A row of the block of the domains */
type DomainRow = { resource: Resource; route?: DomainRoute; dim: boolean };

/**
 * The card of the tenant: its name, whether it is open (its domains
 * listed), its rows, and whether it shows its pager
 */
export type DomainsNode = Node<
  { tenant: string; open: boolean; rows: DomainRow[]; paged: boolean },
  'domains'
>;
export type ClusterNode = Node<{ cluster: EdgeCluster; domains: number; dim: boolean }, 'cluster'>;
export type RegionNode = Node<{ region: Region }, 'region'>;
export type EdgesNode = DomainsNode | ClusterNode | RegionNode;

export type EdgesData = {
  /** The name of the tenant */
  tenant: string;
  /** Whether the card lists its domains, else it stands for them all */
  open: boolean;
  /** The domains of the page of the card (searched, paged) */
  resources: Resource[];
  /** The rows the block has room for: the size of a page, else of the list */
  slots: number;
  /** Whether the block shows its pager */
  paged: boolean;
  clusters: EdgeCluster[];
  /** The routes of every domain, the drawn ones or not (for the counts) */
  routes: DomainRoute[];
};

/** A domain or a cluster the canvas focuses on (hovered or pinned) */
export type Focus = string | null;

/** The places the user dragged nodes to, by node id */
export type Positions = ReadonlyMap<string, XYPosition>;

/** The labels of the edges: of a target (a weight, a priority, or none), of a
 * cluster from the closed card (the count of its domains) */
export type EdgeLabels = {
  target: (target: RouteTarget) => string | undefined;
  domains: (count: number) => string;
};

/**
 * The stroke of each kind of edge, solid: a cluster DNS answers with, a
 * failover backup, a cluster down (taking nothing)
 */
export const EDGE_STYLES = {
  primary: { stroke: 'var(--primary)', strokeWidth: 2 },
  backup: { stroke: 'var(--muted-foreground)', strokeWidth: 1.5, opacity: 0.7 },
  unavailable: { stroke: 'var(--border)', strokeWidth: 1.5 },
} satisfies Record<string, CSSProperties>;

type EdgeKind = keyof typeof EDGE_STYLES;

/** The height of the card of the tenant, open (with its rows) or not */
const domainsHeight = (open: boolean, slots: number, paged: boolean) =>
  open
    ? DOMAINS.header + DOMAINS.search + slots * DOMAINS.row + (paged ? DOMAINS.footer : 0)
    : DOMAINS.header;

/**
 * The nodes and edges of the edges page: the card of the tenant on the
 * left, the clusters down the right in a frame per region (west to east,
 * those of a region ordered so the edges cross little), unless dragged
 * elsewhere (a frame follows its clusters). The open card draws an edge per
 * target of a domain, from its row; the closed one an edge per cluster its
 * domains target, from its header. With a focus, every row, card and edge
 * but its own and those of its neighbors is dimmed.
 */
export function edgesGraphOf(
  { tenant, open, resources, slots, paged, clusters, routes }: EdgesData,
  focus: Focus,
  positions: Positions,
  labels: EdgeLabels,
): { nodes: EdgesNode[]; edges: Edge[] } {
  const routeOf = new Map(routes.map((r) => [r.resourceId, r]));
  const statusOf = new Map(clusters.map((c) => [c.id, c.status]));
  const regions = orderOf(resources, clusters, routeOf);
  // laid out for the open card: opening it moves no cluster
  const placed = layoutOf(domainsHeight(true, slots, paged), regions);
  const at = (id: string) => positions.get(id) ?? placed.get(id)!;

  // the clusters right of the card are entered on the left, else the right
  const cardX = at(DOMAINS_ID).x + DOMAINS.width / 2;
  const into = (clusterId: string): Side =>
    at(clusterId).x + CLUSTER_WIDTH / 2 > cardX ? 'left' : 'right';
  const kindOf = (target: RouteTarget): EdgeKind =>
    statusOf.get(target.clusterId) === 'down'
      ? 'unavailable'
      : (target.priority ?? 1) > 1
        ? 'backup'
        : 'primary';

  const edges: Edge[] = [];
  if (open) {
    for (const r of resources) {
      for (const target of routeOf.get(r.id)?.targets ?? []) {
        if (!statusOf.has(target.clusterId)) continue;
        edges.push(
          edgeOf(
            r.id,
            target.clusterId,
            into(target.clusterId),
            kindOf(target),
            labels.target(target),
          ),
        );
      }
    }
  } else {
    for (const [clusterId, { kind, count }] of tenantTargetsOf(routes, statusOf, kindOf)) {
      edges.push(edgeOf(TENANT_HANDLE, clusterId, into(clusterId), kind, labels.domains(count)));
    }
  }
  const lit = focus ? litBy(focus, edges) : null;
  const dim = (id: string) => lit !== null && !lit.has(id);

  // the domains of each cluster, over every route
  const domainsOf = new Map<string, number>();
  for (const route of routes) {
    for (const t of route.targets)
      domainsOf.set(t.clusterId, (domainsOf.get(t.clusterId) ?? 0) + 1);
  }

  const nodes: EdgesNode[] = [
    ...regions.map(({ region, clusters }) =>
      frameOf(
        region,
        clusters.map((c) => at(c.id)),
      ),
    ),
    {
      id: DOMAINS_ID,
      type: 'domains',
      position: at(DOMAINS_ID),
      width: DOMAINS.width,
      height: domainsHeight(open, slots, paged),
      // dragged by its header only: the rows, the search and the pager take
      // the pointer
      dragHandle: '.domains-drag',
      data: {
        tenant,
        open,
        paged,
        rows: resources.map((resource) => ({
          resource,
          route: routeOf.get(resource.id),
          dim: dim(resource.id),
        })),
      },
    },
    ...regions.flatMap(({ clusters }) =>
      clusters.map((cluster): ClusterNode => ({
        id: cluster.id,
        type: 'cluster',
        position: at(cluster.id),
        width: CLUSTER_WIDTH,
        height: CLUSTER_HEIGHT,
        data: { cluster, domains: domainsOf.get(cluster.id) ?? 0, dim: dim(cluster.id) },
      })),
    ),
  ];

  if (!lit) return { nodes, edges };
  return {
    nodes,
    edges: edges.map((e) =>
      lit.has(e.id)
        ? // the edges in focus over the others
          { ...e, zIndex: 1 }
        : { ...e, label: undefined, style: { ...e.style, opacity: 0.12 } },
    ),
  };
}

type RegionClusters = { region: Region; clusters: EdgeCluster[] };

// The regions west to east, the clusters of each by the mean row of the
// domains targeting them (the barycenter heuristic), so the edges from the
// rows cross little
function orderOf(
  resources: Resource[],
  clusters: EdgeCluster[],
  routeOf: Map<string, DomainRoute>,
): RegionClusters[] {
  const rowsTo = (c: EdgeCluster) =>
    resources.flatMap((r, i) =>
      routeOf.get(r.id)?.targets.some((t) => t.clusterId === c.id) ? [i] : [],
    );
  return REGIONS.map((region) => ({
    region,
    clusters: byMean(
      clusters.filter((c) => c.region === region),
      rowsTo,
    ),
  })).filter((g) => g.clusters.length > 0);
}

// The items sorted by the mean of their rows (stable; those with none last)
function byMean<T>(items: T[], valuesOf: (item: T) => number[]): T[] {
  const mean = new Map(
    items.map((item) => {
      const rows = valuesOf(item);
      return [item, rows.length ? rows.reduce((a, b) => a + b, 0) / rows.length : Infinity];
    }),
  );
  return [...items].sort((a, b) => mean.get(a)! - mean.get(b)!);
}

// The places of the block of the domains (of height) on the left and of
// the clusters, in the frames of their regions, down the right: the frames
// spread (up to MAX_SPREAD times their gaps) and centred on the block when
// it is the taller, else the block centred on them
function layoutOf(height: number, regions: RegionClusters[]): Map<string, XYPosition> {
  const frames = regions.map(
    (g) =>
      REGION_TITLE + g.clusters.length * (CLUSTER_HEIGHT + CLUSTER_GAP) - CLUSTER_GAP + REGION_PAD,
  );
  const framesHeight = frames.reduce((a, h) => a + h, 0);
  const gaps = Math.max(frames.length - 1, 0);
  const total = Math.max(height, framesHeight + gaps * REGION_GAP);
  const gap = gaps ? Math.min(MAX_SPREAD * REGION_GAP, (total - framesHeight) / gaps) : 0;

  const placed = new Map<string, XYPosition>([[DOMAINS_ID, { x: 0, y: (total - height) / 2 }]]);
  const x = DOMAINS.width + COLUMN_GAP + REGION_PAD;
  let y = (total - framesHeight - gaps * gap) / 2;
  regions.forEach((g, i) => {
    g.clusters.forEach((c, j) =>
      placed.set(c.id, { x, y: y + REGION_TITLE + j * (CLUSTER_HEIGHT + CLUSTER_GAP) }),
    );
    y += frames[i]! + gap;
  });
  return placed;
}

// The frame of a region around its clusters (at their places): behind them,
// fixed (it follows them, it is not dragged)
function frameOf(region: Region, cards: XYPosition[]): RegionNode {
  const left = Math.min(...cards.map((p) => p.x)) - REGION_PAD;
  const top = Math.min(...cards.map((p) => p.y)) - REGION_TITLE;
  const right = Math.max(...cards.map((p) => p.x)) + CLUSTER_WIDTH + REGION_PAD;
  const bottom = Math.max(...cards.map((p) => p.y)) + CLUSTER_HEIGHT + REGION_PAD;
  return {
    id: `region-${region}`,
    type: 'region',
    position: { x: left, y: top },
    width: right - left,
    height: bottom - top,
    data: { region },
    draggable: false,
    zIndex: -1,
  };
}

// The domain or cluster in focus, its edges and what is at their other end
function litBy(focus: string, edges: Edge[]): Set<string> {
  const lit = new Set([focus]);
  for (const e of edges) {
    if (e.sourceHandle !== focus && e.target !== focus) continue;
    lit.add(e.id).add(e.sourceHandle!).add(e.target);
  }
  return lit;
}

// The clusters the domains of the tenant target (over every route), each
// with the count of its domains and the kind of its edge from the closed
// card: primary when one domain answers with it, else backup, unavailable
// when it is down
function tenantTargetsOf(
  routes: DomainRoute[],
  statusOf: Map<string, string>,
  kindOf: (target: RouteTarget) => EdgeKind,
): Map<string, { kind: EdgeKind; count: number }> {
  const rank: Record<EdgeKind, number> = { primary: 2, backup: 1, unavailable: 0 };
  const targets = new Map<string, { kind: EdgeKind; count: number }>();
  for (const route of routes) {
    for (const target of route.targets) {
      if (!statusOf.has(target.clusterId)) continue;
      const kind = kindOf(target);
      const seen = targets.get(target.clusterId);
      targets.set(target.clusterId, {
        kind: seen && rank[seen.kind] > rank[kind] ? seen.kind : kind,
        count: (seen?.count ?? 0) + 1,
      });
    }
  }
  return targets;
}

// An edge from a handle of the card (the row of a domain, by its id, or
// its header) to a cluster, entered on a side, of a kind of EDGE_STYLES
function edgeOf(
  handle: string,
  clusterId: string,
  into: Side,
  kind: EdgeKind,
  label: string | undefined,
): Edge {
  return {
    id: `${handle}-${clusterId}`,
    source: DOMAINS_ID,
    target: clusterId,
    sourceHandle: handle,
    targetHandle: into,
    style: EDGE_STYLES[kind],
    label,
    labelStyle: { fill: 'var(--muted-foreground)', fontSize: 11 },
    labelBgStyle: { fill: 'var(--background)' },
    labelBgPadding: [4, 2],
    markerEnd: { type: MarkerType.ArrowClosed, width: 14, height: 14 },
  };
}

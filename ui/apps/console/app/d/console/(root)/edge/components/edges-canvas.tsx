'use client';

import { useCallback, useMemo, useState } from 'react';
import { useTranslations } from 'next-intl';
import type { NodeChange, NodeMouseHandler, NodeTypes, OnNodeDrag } from '@xyflow/react';

import { FlowShell } from '@/app/d/console/components/flow/flow-shell';
import { StatusDot } from '@/app/d/console/components/flow/status-dot';
import { CLUSTER_STATUSES, STEERING_POLICIES, type RouteTarget } from '@/lib/type/edges';
import {
  EDGE_STYLES,
  edgesGraphOf,
  type Focus,
  type Positions,
  type EdgesData,
  type EdgesNode,
} from './edges-graph';
import { DomainsControlsContext, DomainsNode, type DomainsControls } from './domains-block';
import { CLUSTER_COLORS, ClusterNode, PolicyBadge, RegionNode } from './edges-nodes';

const NODE_TYPES: NodeTypes = { domains: DomainsNode, cluster: ClusterNode, region: RegionNode };

// The domains of a page of the block
const PAGE_SIZE = 10;

// The node a hover, a click or a drag focuses: a cluster (the block of the
// domains focuses its rows itself, the frames of the regions take none)
const focusOf = (node: EdgesNode): Focus => (node.type === 'cluster' ? node.id : null);

// The kinds of edge the legend explains, as a sample of their stroke
const LINES = Object.keys(EDGE_STYLES) as (keyof typeof EDGE_STYLES)[];

/** Every domain of the tenant, the clusters, and the routes of the domains */
export type EdgesTopology = Pick<EdgesData, 'resources' | 'clusters' | 'routes'>;

/**
 * The domains of the tenant steered by DNS to the edge clusters, on a pan
 * and zoom canvas: the domains in one block (searched, paged) on the left,
 * the clusters on the right. Hovering a domain or a cluster highlights its
 * edges and what is at their other end; a click pins it, a second one
 * unpins it. The block and the cards drag anywhere.
 */
export function EdgesCanvas({ topology }: { topology: EdgesTopology }) {
  const t = useTranslations('Edges');
  const [query, setQuery] = useState('');
  const [page, setPage] = useState(0);
  const [hovered, setHovered] = useState<Focus>(null);
  const [pinned, setPinned] = useState<Focus>(null);
  // where the user dragged the block and the cards: kept across the pages
  const [positions, setPositions] = useState<Positions>(new Map());
  // the last card (or the block) dragged stays on top
  const [top, setTop] = useState<string | null>(null);
  const focus = hovered ?? pinned;

  const labelOf = useCallback(
    (target: RouteTarget) => {
      if (target.weight !== undefined) return `${target.weight}%`;
      if (target.priority !== undefined)
        return target.priority === 1 ? t('primary') : t('backup', { n: target.priority - 1 });
      return undefined;
    },
    [t],
  );
  // the domains the search matches (by name or domain), and those of the page
  const { resources, clusters, routes } = topology;
  const matches = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return resources;
    return resources.filter(
      (r) => r.name.toLowerCase().includes(q) || r.domain.toLowerCase().includes(q),
    );
  }, [resources, query]);
  const data: EdgesData = useMemo(
    () => ({
      resources: matches.slice(page * PAGE_SIZE, (page + 1) * PAGE_SIZE),
      // the block keeps its size while searching
      slots: Math.min(PAGE_SIZE, resources.length),
      paged: resources.length > PAGE_SIZE,
      clusters,
      routes,
    }),
    [matches, page, resources.length, clusters, routes],
  );
  const controls: DomainsControls = useMemo(
    () => ({
      query,
      setQuery: (q: string) => {
        setQuery(q);
        setPage(0);
      },
      page,
      setPage,
      pageSize: PAGE_SIZE,
      matches: matches.length,
      total: resources.length,
      onHover: setHovered,
      onPin: (id: string) => setPinned((p) => (p === id ? null : id)),
    }),
    [query, page, matches.length, resources.length],
  );

  const { nodes, edges } = useMemo(() => {
    const graph = edgesGraphOf(data, focus, positions, labelOf);
    const nodes = graph.nodes.map((n) => (n.id === top ? { ...n, zIndex: 1000 } : n));
    return { nodes, edges: graph.edges };
  }, [data, focus, positions, labelOf, top]);
  const onDragStart: OnNodeDrag<EdgesNode> = useCallback((_, node) => setTop(node.id), []);

  const onEnter: NodeMouseHandler<EdgesNode> = useCallback(
    (_, node) => setHovered(focusOf(node)),
    [],
  );
  const onLeave: NodeMouseHandler<EdgesNode> = useCallback(() => setHovered(null), []);
  const onClick: NodeMouseHandler<EdgesNode> = useCallback(
    // the block pins its rows itself (onPin), the frames pin nothing
    (_, node) => {
      const id = focusOf(node);
      if (id) setPinned((p) => (p === id ? null : id));
    },
    [],
  );

  const onNodesChange = useCallback((changes: NodeChange<EdgesNode>[]) => {
    const moved = changes.flatMap((c) =>
      c.type === 'position' && c.position ? [[c.id, c.position] as const] : [],
    );
    if (!moved.length) return;
    setPositions((p) => {
      const next = new Map(p);
      for (const [id, position] of moved) next.set(id, position);
      return next;
    });
  }, []);

  const onPaneClick = useCallback(() => setPinned(null), []);

  return (
    <DomainsControlsContext value={controls}>
      <FlowShell
        nodes={nodes}
        edges={edges}
        nodeTypes={NODE_TYPES}
        nodesDraggable
        onNodesChange={onNodesChange}
        onNodeDragStart={onDragStart}
        // the screen under the bars and the page header, less 9rem for the
        // padding, the sample note and the legend: the page fits the screen
        heightClassName="h-[calc(100dvh-var(--console-bar-height)-var(--console-page-header-height)-9rem)] min-h-[360px]"
        onNodeMouseEnter={onEnter}
        onNodeMouseLeave={onLeave}
        onNodeClick={onClick}
        onPaneClick={onPaneClick}
        legend={
          <>
            {CLUSTER_STATUSES.map((s) => (
              <StatusDot key={s} color={CLUSTER_COLORS[s]} label={t(`status.${s}`)} />
            ))}
            {LINES.map((l) => (
              <span key={l} className="flex items-center gap-1.5 text-[11px] text-muted-foreground">
                <svg width="24" height="6" aria-hidden>
                  <line x1="0" y1="3" x2="24" y2="3" {...EDGE_STYLES[l]} strokeWidth="2" />
                </svg>
                {t(`legend.${l}`)}
              </span>
            ))}
            {STEERING_POLICIES.map((p) => (
              <PolicyBadge key={p} policy={p} />
            ))}
            <span className="text-[11px] text-muted-foreground">{t('legend.focusHint')}</span>
          </>
        }
      />
    </DomainsControlsContext>
  );
}

import { MarkerType, type Edge, type Node } from '@xyflow/react';

import type { Flow, Stage, StageId } from './flow-status';

export const NODE_WIDTH = 228;
export const NODE_HEIGHT = 156;
// Between two columns of a zone, two rows, and two zones
const COL_GAP = 40;
const ROW_GAP = 48;
const ZONE_GAP = 56;
// Inside a zone: the padding, the band of its title, and the strip over
// the stages the passthrough edge runs along (the DMZ open)
const ZONE_PAD = 24;
const ZONE_TITLE = 40;
const DETOUR = 40;

export type ZoneId = 'internet' | 'dmz' | 'origin';

export type StageNode = Node<{ stage: Stage }, 'stage'>;
/** The DMZ closed: one card of its stages, opened by a click */
export type DmzNode = Node<{ stages: Stage[]; onOpen: () => void }, 'dmz'>;
/** A zone; the open DMZ closes from its title */
export type ZoneNode = Node<{ zone: ZoneId; onClose?: () => void }, 'zone'>;
export type FlowNode = StageNode | DmzNode | ZoneNode;

/** The passthrough edge: the y it runs along over the stages */
export type DetourEdge = Edge<{ y: number }, 'detour'>;

// The side of a node a handle sits on: the ids of a source handle and of a
// target one are `<side>` and `<side>-in` (see StageNode)
type Side = 'right' | 'top' | 'bottom' | 'left';

// A card of the canvas: a stage, or the closed DMZ
type CardId = StageId | 'dmz';

type ZoneSpec = { zone: ZoneId; cols: number; cells: [CardId, number, number][] };

// The zones left to right, and the cell [column, row] of each of their
// cards. The open DMZ (the edge) reads like text: the first row left to
// right, then the second; the client enters level with the first row and
// the origin leaves level with the last. Closed, it is one card two
// columns wide, the three zones on one row.
const OPEN: ZoneSpec[] = [
  { zone: 'internet', cols: 1, cells: [['client', 0, 0]] },
  {
    zone: 'dmz',
    cols: 5,
    cells: [
      ['xdp', 0, 0],
      ['tls', 1, 0],
      ['caching', 2, 0],
      ['ratelimit', 3, 0],
      ['waitingroom', 4, 0],
      ['secrule', 0, 1],
      ['ruleset', 1, 1],
      ['trafficrule', 2, 1],
      ['router', 3, 1],
    ],
  },
  { zone: 'origin', cols: 1, cells: [['upstream', 0, 1]] },
];
const CLOSED: ZoneSpec[] = [
  { zone: 'internet', cols: 1, cells: [['client', 0, 0]] },
  { zone: 'dmz', cols: 2, cells: [['dmz', 0, 0]] },
  { zone: 'origin', cols: 1, cells: [['upstream', 0, 0]] },
];

/** The width of the closed DMZ card: two columns */
export const DMZ_WIDTH = 2 * NODE_WIDTH + COL_GAP;

// Where each card sits, the x span of each zone, their height, and the y
// of the passthrough edge (open only: the strip over the stages)
type Layout = {
  cells: Map<CardId, { x: number; y: number; row: number }>;
  zones: { zone: ZoneId; x: number; width: number }[];
  height: number;
  detourY: number;
};

function layout(specs: ZoneSpec[], rows: number, detour: number): Layout {
  const top = ZONE_TITLE + detour;
  const cells: Layout['cells'] = new Map();
  const zones: Layout['zones'] = [];
  let x = 0;
  for (const { zone, cols, cells: zoneCells } of specs) {
    const width = 2 * ZONE_PAD + cols * NODE_WIDTH + (cols - 1) * COL_GAP;
    zones.push({ zone, x, width });
    for (const [id, col, row] of zoneCells) {
      cells.set(id, {
        x: x + ZONE_PAD + col * (NODE_WIDTH + COL_GAP),
        y: top + row * (NODE_HEIGHT + ROW_GAP),
        row,
      });
    }
    x += width + ZONE_GAP;
  }
  const height = top + rows * NODE_HEIGHT + (rows - 1) * ROW_GAP + ZONE_PAD;
  return { cells, zones, height, detourY: ZONE_TITLE + detour / 2 };
}

const LAYOUT_OPEN = layout(OPEN, 2, DETOUR);
const LAYOUT_CLOSED = layout(CLOSED, 1, 0);

/** How the canvas draws the DMZ: open (its stages) or closed, and the toggle */
export type DmzView = { open: boolean; toggle: () => void };

/**
 * The nodes and edges of a flow, at fixed positions. The live edges are the
 * way a request takes: through the chain, or TLS straight to the origin.
 * The closed DMZ stands for its stages: the request enters and leaves it.
 */
export function graphOf(
  flow: Flow,
  passthroughLabel: string,
  dmz: DmzView,
): { nodes: FlowNode[]; edges: Edge[] } {
  const at = dmz.open ? LAYOUT_OPEN : LAYOUT_CLOSED;
  const zones = at.zones.map(({ zone, x, width }): ZoneNode => ({
    id: `zone-${zone}`,
    type: 'zone',
    position: { x, y: 0 },
    width,
    height: at.height,
    data: { zone, onClose: zone === 'dmz' && dmz.open ? dmz.toggle : undefined },
    zIndex: -1,
  }));
  const stageNode = (stage: Stage): StageNode => ({
    id: stage.id,
    type: 'stage',
    position: at.cells.get(stage.id)!,
    width: NODE_WIDTH,
    height: NODE_HEIGHT,
    data: { stage },
  });

  if (!dmz.open) {
    const ends = flow.stages.filter((s) => at.cells.has(s.id));
    const inner = flow.stages.filter((s) => !at.cells.has(s.id));
    const card: DmzNode = {
      id: 'dmz',
      type: 'dmz',
      position: at.cells.get('dmz')!,
      width: DMZ_WIDTH,
      height: NODE_HEIGHT,
      data: { stages: inner, onOpen: dmz.toggle },
    };
    return {
      nodes: [...zones, ...ends.map(stageNode), card],
      edges: [
        edgeOf('smoothstep', 'client', 'dmz', ['right', 'left'], true),
        {
          ...edgeOf('smoothstep', 'dmz', 'upstream', ['right', 'left'], true),
          label: flow.passthrough ? passthroughLabel : undefined,
        },
      ],
    };
  }

  const edges: Edge[] = flow.stages.slice(1).map((to, i) => {
    const from = flow.stages[i]!;
    const live = !from.bypassed && !to.bypassed;
    return edgeOf('smoothstep', from.id, to.id, sidesOf(from.id, to.id), live);
  });
  edges.push({
    ...edgeOf('detour', 'tls', 'upstream', ['top', 'top'], flow.passthrough),
    data: { y: at.detourY },
    label: passthroughLabel,
  });
  return { nodes: [...zones, ...flow.stages.map(stageNode)], edges };
}

// The handles an edge leaves and enters by: along a row, else (the line
// break of the DMZ) down into the gap between the rows and back to the
// start of the next one, so it passes no card
function sidesOf(from: StageId, to: StageId): [Side, Side] {
  return LAYOUT_OPEN.cells.get(to)!.row > LAYOUT_OPEN.cells.get(from)!.row
    ? ['bottom', 'top']
    : ['right', 'left'];
}

// An edge: the live ones in the primary color, their dashes moving
// (xyflow's `animated`), the others dashed and faint
function edgeOf(
  type: 'smoothstep' | 'detour',
  from: CardId,
  to: CardId,
  [source, target]: [Side, Side],
  live: boolean,
): Edge {
  return {
    id: `${from}-${to}`,
    type,
    source: from,
    target: to,
    sourceHandle: source,
    targetHandle: `${target}-in`,
    animated: live,
    style: live
      ? { stroke: 'var(--primary)', strokeWidth: 2 }
      : { stroke: 'var(--border)', strokeWidth: 1.5, strokeDasharray: '6 4' },
    markerEnd: { type: MarkerType.ArrowClosed, width: 16, height: 16 },
  };
}

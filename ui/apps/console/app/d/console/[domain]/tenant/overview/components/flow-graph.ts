import { MarkerType, type Edge, type Node } from '@xyflow/react';

import type { Flow, Stage, StageId } from './flow-status';

export const NODE_WIDTH = 228;
export const NODE_HEIGHT = 156;
// Between two columns of a zone, two rows, and two zones
const COL_GAP = 40;
const ROW_GAP = 48;
const ZONE_GAP = 56;
// Inside a zone: the padding, the band of its title, and the strip over
// the stages the passthrough edge runs along
const ZONE_PAD = 24;
const ZONE_TITLE = 40;
const DETOUR = 40;

export type ZoneId = 'internet' | 'dmz' | 'origin';

export type StageNode = Node<{ stage: Stage }, 'stage'>;
export type ZoneNode = Node<{ zone: ZoneId }, 'zone'>;
export type FlowNode = StageNode | ZoneNode;

/** The passthrough edge: the y it runs along over the stages */
export type DetourEdge = Edge<{ y: number }, 'detour'>;

// The side of a node a handle sits on: the ids of a source handle and of a
// target one are `<side>` and `<side>-in` (see StageNode)
type Side = 'right' | 'top' | 'bottom' | 'left';

// The zones left to right, and the cell [column, row] of each of their
// stages. The DMZ (the edge) reads like text: the first row left to right,
// then the second; the client enters level with the first row and the
// origin leaves level with the last.
const ZONES: { zone: ZoneId; cols: number; cells: [StageId, number, number][] }[] = [
  { zone: 'internet', cols: 1, cells: [['client', 0, 0]] },
  {
    zone: 'dmz',
    cols: 4,
    cells: [
      ['xdp', 0, 0],
      ['tls', 1, 0],
      ['caching', 2, 0],
      ['ratelimit', 3, 0],
      ['waitingroom', 0, 1],
      ['secrule', 1, 1],
      ['ruleset', 2, 1],
      ['router', 3, 1],
    ],
  },
  { zone: 'origin', cols: 1, cells: [['upstream', 0, 1]] },
];

const ROWS = 2;
const STAGES_TOP = ZONE_TITLE + DETOUR;
const ZONE_HEIGHT = STAGES_TOP + ROWS * NODE_HEIGHT + (ROWS - 1) * ROW_GAP + ZONE_PAD;
const DETOUR_Y = ZONE_TITLE + DETOUR / 2;

// Where each stage sits, and the x span of each zone
type Layout = {
  cells: Map<StageId, { x: number; y: number; row: number }>;
  zones: { zone: ZoneId; x: number; width: number }[];
};

function layout(): Layout {
  const cells: Layout['cells'] = new Map();
  const zones: Layout['zones'] = [];
  let x = 0;
  for (const { zone, cols, cells: zoneCells } of ZONES) {
    const width = 2 * ZONE_PAD + cols * NODE_WIDTH + (cols - 1) * COL_GAP;
    zones.push({ zone, x, width });
    for (const [id, col, row] of zoneCells) {
      cells.set(id, {
        x: x + ZONE_PAD + col * (NODE_WIDTH + COL_GAP),
        y: STAGES_TOP + row * (NODE_HEIGHT + ROW_GAP),
        row,
      });
    }
    x += width + ZONE_GAP;
  }
  return { cells, zones };
}

const LAYOUT = layout();

/**
 * The nodes and edges of a flow, at fixed positions. The live edges are the
 * way a request takes: through the chain, or TLS straight to the origin
 */
export function graphOf(
  flow: Flow,
  passthroughLabel: string,
): { nodes: FlowNode[]; edges: Edge[] } {
  const nodes: FlowNode[] = [
    ...LAYOUT.zones.map(({ zone, x, width }): ZoneNode => ({
      id: `zone-${zone}`,
      type: 'zone',
      position: { x, y: 0 },
      width,
      height: ZONE_HEIGHT,
      data: { zone },
      zIndex: -1,
    })),
    ...flow.stages.map((stage): StageNode => {
      const { x, y } = LAYOUT.cells.get(stage.id)!;
      return {
        id: stage.id,
        type: 'stage',
        position: { x, y },
        width: NODE_WIDTH,
        height: NODE_HEIGHT,
        data: { stage },
      };
    }),
  ];

  const edges: Edge[] = flow.stages.slice(1).map((to, i) => {
    const from = flow.stages[i]!;
    const live = !from.bypassed && !to.bypassed;
    return edgeOf('smoothstep', from.id, to.id, sidesOf(from.id, to.id), live);
  });
  edges.push({
    ...edgeOf('detour', 'tls', 'upstream', ['top', 'top'], flow.passthrough),
    data: { y: DETOUR_Y },
    label: passthroughLabel,
  });
  return { nodes, edges };
}

// The handles an edge leaves and enters by: along a row, else (the line
// break of the DMZ) down into the gap between the rows and back to the
// start of the next one, so it passes no card
function sidesOf(from: StageId, to: StageId): [Side, Side] {
  return LAYOUT.cells.get(to)!.row > LAYOUT.cells.get(from)!.row
    ? ['bottom', 'top']
    : ['right', 'left'];
}

// An edge: the live ones in the primary color, their dashes moving
// (xyflow's `animated`), the others dashed and faint
function edgeOf(
  type: 'smoothstep' | 'detour',
  from: StageId,
  to: StageId,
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

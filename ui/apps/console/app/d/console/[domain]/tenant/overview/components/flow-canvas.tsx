'use client';

import { useMemo } from 'react';
import { useTranslations } from 'next-intl';
import type { EdgeTypes, NodeTypes } from '@xyflow/react';

import { FlowShell } from '@/app/d/console/components/flow/flow-shell';
import { graphOf } from './flow-graph';
import type { Flow, LegendState } from './flow-status';
import { DetourEdge } from './detour-edge';
import { StageNode, StateBadge } from './stage-node';
import { ZoneNode } from './zone-node';

const NODE_TYPES: NodeTypes = { stage: StageNode, zone: ZoneNode };
const EDGE_TYPES: EdgeTypes = { detour: DetourEdge };

// The states the legend explains, in the order of a request's concern
const LEGEND: LegendState[] = ['active', 'always', 'inactive', 'warning', 'yamlOnly', 'unknown'];

/**
 * The flow of a request on a pan and zoom canvas, left to right through
 * the internet, the DMZ (the edge) and the origin: a stage per node at a
 * fixed place, the way the request takes highlighted
 */
export function FlowCanvas({ flow }: { flow: Flow }) {
  const t = useTranslations('TenantOverview');
  const { nodes, edges } = useMemo(() => graphOf(flow, t('passthrough')), [flow, t]);

  return (
    <FlowShell
      nodes={nodes}
      edges={edges}
      nodeTypes={NODE_TYPES}
      edgeTypes={EDGE_TYPES}
      legend={LEGEND.map((state) => (
        <span key={state} className="flex items-center gap-1.5">
          <StateBadge state={state} />
          <span className="text-xs text-muted-foreground">{t(`legend.${state}`)}</span>
        </span>
      ))}
    />
  );
}

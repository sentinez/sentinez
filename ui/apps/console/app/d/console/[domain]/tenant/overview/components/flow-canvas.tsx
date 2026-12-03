'use client';

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslations } from 'next-intl';
import { ReactFlowProvider, useReactFlow, type EdgeTypes, type NodeTypes } from '@xyflow/react';

import { FlowShell } from '@/app/d/console/components/flow/flow-shell';
import { graphOf } from './flow-graph';
import type { Flow, LegendState } from './flow-status';
import { DetourEdge } from './detour-edge';
import { DmzNode } from './dmz-node';
import { StageNode, StateBadge } from './stage-node';
import { ZoneNode } from './zone-node';

const NODE_TYPES: NodeTypes = { stage: StageNode, dmz: DmzNode, zone: ZoneNode };
const EDGE_TYPES: EdgeTypes = { detour: DetourEdge };

// The states the legend explains, in the order of a request's concern
const LEGEND: LegendState[] = ['active', 'always', 'inactive', 'warning', 'yamlOnly', 'unknown'];

// The view refitted when the DMZ opens or closes, as FlowShell fits it
const REFIT = { padding: 0.04, duration: 300 };

/**
 * The flow of a request on a pan and zoom canvas, left to right through
 * the internet, the DMZ (the edge) and the origin: the DMZ closed, one
 * card of its stages, until a click opens it (a stage per node at a fixed
 * place); the way the request takes highlighted. The links of a stage are
 * in its right-click menu.
 */
export function FlowCanvas({ flow }: { flow: Flow }) {
  return (
    // the provider above the canvas: FlowGraph refits its view
    <ReactFlowProvider>
      <FlowGraph flow={flow} />
    </ReactFlowProvider>
  );
}

function FlowGraph({ flow }: { flow: Flow }) {
  const t = useTranslations('TenantOverview');
  const [open, setOpen] = useState(false);
  const toggle = useCallback(() => setOpen((o) => !o), []);
  const { nodes, edges } = useMemo(
    () => graphOf(flow, t('passthrough'), { open, toggle }),
    [flow, t, open, toggle],
  );

  // the canvas changes size with the DMZ: fit it again, once drawn (not
  // when first drawn: FlowShell fits it)
  const { fitView } = useReactFlow();
  const drawn = useRef(false);
  useEffect(() => {
    if (!drawn.current) {
      drawn.current = true;
      return;
    }
    const frame = requestAnimationFrame(() => void fitView(REFIT));
    return () => cancelAnimationFrame(frame);
  }, [open, fitView]);

  return (
    <FlowShell
      nodes={nodes}
      edges={edges}
      nodeTypes={NODE_TYPES}
      edgeTypes={EDGE_TYPES}
      legend={
        <>
          {LEGEND.map((state) => (
            <span key={state} className="flex items-center gap-1.5">
              <StateBadge state={state} />
              <span className="text-xs text-muted-foreground">{t(`legend.${state}`)}</span>
            </span>
          ))}
          <span className="text-xs text-muted-foreground">{t('dmz.menuHint')}</span>
        </>
      }
    />
  );
}

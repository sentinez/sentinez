'use client';

import '@xyflow/react/dist/style.css';

import { useTheme } from 'next-themes';
import {
  Background,
  Controls,
  Panel,
  ReactFlow,
  type Edge,
  type Node,
  type ReactFlowProps,
} from '@xyflow/react';

import { cn } from '@sentinez/ui/lib/utils';

type FlowShellProps<N extends Node, E extends Edge> = ReactFlowProps<N, E> & {
  /** The height of the canvas, a Tailwind class */
  heightClassName?: string;
  /** Under the canvas: its legend */
  legend?: React.ReactNode;
  /** Over the canvas, in its top right corner: its actions */
  actions?: React.ReactNode;
};

const FIT_VIEW = { padding: 0.04 };

/**
 * A diagram on a pan and zoom canvas, fitted to it, the page scrolling over
 * it; read-only by default (nothing to drag, connect or select), the props
 * override it
 */
export function FlowShell<N extends Node, E extends Edge>({
  heightClassName = 'h-[clamp(360px,38vw,70vh)]',
  legend,
  actions,
  ...props
}: FlowShellProps<N, E>) {
  const { resolvedTheme } = useTheme();

  return (
    <div className="flex min-w-0 flex-col gap-3">
      <div
        className={cn('w-full overflow-hidden rounded-xl border bg-background', heightClassName)}
      >
        <ReactFlow
          colorMode={resolvedTheme === 'dark' ? 'dark' : 'light'}
          fitView
          fitViewOptions={FIT_VIEW}
          minZoom={0.1}
          maxZoom={1.5}
          nodesDraggable={false}
          nodesConnectable={false}
          elementsSelectable={false}
          zoomOnScroll={false}
          preventScrolling={false}
          {...props}
        >
          <Background gap={24} />
          <Controls showInteractive={false} />
          {actions && <Panel position="top-right">{actions}</Panel>}
        </ReactFlow>
      </div>
      {legend && <div className="flex flex-wrap items-center gap-x-4 gap-y-1">{legend}</div>}
    </div>
  );
}

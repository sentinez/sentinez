'use client';

import { BaseEdge, type EdgeProps } from '@xyflow/react';

import type { DetourEdge as DetourEdgeType } from './flow-graph';

// The radius of the corners of the path
const RADIUS = 12;

/**
 * An edge between two handles on the same side (top or bottom) that runs
 * along a fixed y past the stages between them: the TLS passthrough, from
 * the edge to the origin
 */
export function DetourEdge({
  sourceX,
  sourceY,
  targetX,
  targetY,
  data,
  label,
  style,
  markerEnd,
}: EdgeProps<DetourEdgeType>) {
  // graphOf always sets the y; the fallback only keeps the type honest
  const y = data?.y ?? sourceY;
  // up when the detour runs over the handles, down when under them
  const v = y < sourceY ? -1 : 1;
  const r = Math.min(RADIUS, Math.abs(targetX - sourceX) / 2, Math.abs(y - sourceY));
  const h = Math.sign(targetX - sourceX) || 1;
  const path = [
    `M ${sourceX} ${sourceY}`,
    `L ${sourceX} ${y - v * r}`,
    `Q ${sourceX} ${y} ${sourceX + h * r} ${y}`,
    `L ${targetX - h * r} ${y}`,
    `Q ${targetX} ${y} ${targetX} ${y - v * r}`,
    `L ${targetX} ${targetY}`,
  ].join(' ');

  return (
    <BaseEdge
      path={path}
      style={style}
      markerEnd={markerEnd}
      label={label}
      labelX={(sourceX + targetX) / 2}
      labelY={y}
      labelStyle={{ fill: 'var(--muted-foreground)', fontSize: 12 }}
      labelBgStyle={{ fill: 'var(--background)' }}
      labelBgPadding={[6, 2]}
    />
  );
}

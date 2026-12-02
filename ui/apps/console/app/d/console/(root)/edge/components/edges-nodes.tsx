'use client';

import { useTranslations } from 'next-intl';
import { Position, type NodeProps } from '@xyflow/react';
import { Earth, MapPin, Server } from 'lucide-react';

import { Badge } from '@sentinez/ui/components/badge';
import { cn } from '@sentinez/ui/lib/utils';
import {
  FlowCard,
  HiddenHandles,
  type FlowHandle,
} from '@/app/d/console/components/flow/flow-card';
import { StatusDot } from '@/app/d/console/components/flow/status-dot';
import type { ClusterStatus, SteeringPolicy } from '@/lib/type/edges';
import type { ClusterNode as ClusterNodeType, RegionNode as RegionNodeType } from './edges-graph';

// The handles of a cluster, by the side as its id: edgesGraphOf enters it
// on the side facing the domains
const TARGETS: FlowHandle[] = [
  { id: 'left', type: 'target', position: Position.Left },
  { id: 'right', type: 'target', position: Position.Right },
];

/** The color of the dot of each cluster status: Tailwind theme variables */
export const CLUSTER_COLORS: Record<ClusterStatus, string> = {
  healthy: 'var(--color-emerald-500)',
  degraded: 'var(--color-amber-500)',
  down: 'var(--color-red-500)',
};

// A card of the canvas, dragged by any point of it
const DRAG = 'cursor-grab active:cursor-grabbing';

/** A steering policy as a small pill, its description on hover */
export function PolicyBadge({ policy, className }: { policy: SteeringPolicy; className?: string }) {
  const t = useTranslations('Edges.policies');
  return (
    <Badge
      variant="outline"
      className={cn(
        'h-4 shrink-0 cursor-help px-1.5 text-[10px] tracking-wide uppercase',
        className,
      )}
      title={t(`${policy}.description`)}
    >
      {t(`${policy}.name`)}
    </Badge>
  );
}

/** An edge cluster: where it is, its health, its size and its addresses */
export function ClusterNode({ data }: NodeProps<ClusterNodeType>) {
  const t = useTranslations('Edges');
  const { cluster } = data;

  return (
    <FlowCard
      dim={data.dim}
      faint={cluster.status === 'down'}
      className={cn(DRAG, 'justify-center gap-1 px-3 py-2')}
    >
      <HiddenHandles handles={TARGETS} />
      <div className="flex items-center gap-2">
        <Server className="size-3.5 shrink-0 text-muted-foreground" aria-hidden />
        <span className="truncate font-mono text-sm font-medium">{cluster.name}</span>
        <StatusDot
          color={CLUSTER_COLORS[cluster.status]}
          label={t(`status.${cluster.status}`)}
          className="ml-auto"
        />
      </div>
      <p className="flex items-center gap-1 text-xs text-muted-foreground">
        <MapPin className="size-3 shrink-0" aria-hidden />
        <span className="truncate">
          {cluster.city}, {cluster.country}
        </span>
        <span className="ml-auto shrink-0 font-medium text-foreground tabular-nums">
          {t('nodes', { count: cluster.nodes })} · {t('domainsCount', { count: data.domains })}
        </span>
      </p>
      <p
        className="truncate font-mono text-[11px] text-muted-foreground"
        title={cluster.anycast.join(', ')}
      >
        {t('anycast')} {cluster.anycast.join(' · ')}
      </p>
    </FlowCard>
  );
}

/** The frame of a region around its clusters */
export function RegionNode({ data }: NodeProps<RegionNodeType>) {
  const t = useTranslations('Edges.regions');
  return (
    <div className="size-full rounded-2xl border border-dashed bg-muted/30 px-3 py-2">
      <div className="flex items-center gap-1.5 text-xs font-semibold text-muted-foreground">
        <Earth className="size-3.5" aria-hidden />
        {t(data.region)}
      </div>
    </div>
  );
}

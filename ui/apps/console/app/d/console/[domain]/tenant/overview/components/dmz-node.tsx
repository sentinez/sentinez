'use client';

import { useTranslations } from 'next-intl';
import { Position, type NodeProps } from '@xyflow/react';
import { ChevronsLeftRight } from 'lucide-react';

import {
  FlowCard,
  HiddenHandles,
  type FlowHandle,
} from '@/app/d/console/components/flow/flow-card';
import type { DmzNode as DmzNodeType } from './flow-graph';
import { StageMenu } from './stage-menu';
import { STAGE_ICONS, StateBadge } from './stage-node';

// The handles of the edges in and out of the closed DMZ (see graphOf)
const HANDLES: FlowHandle[] = [
  { id: 'right', type: 'source', position: Position.Right },
  { id: 'left-in', type: 'target', position: Position.Left },
];

/**
 * The DMZ closed: its stages, each with its state, on one card; a click
 * opens it, the right-click menu too and holds the links of its stages
 */
export function DmzNode({ data }: NodeProps<DmzNodeType>) {
  const t = useTranslations('TenantOverview');
  const { stages, onOpen } = data;
  const on = stages.filter(
    (s) => !s.bypassed && (s.state === 'active' || s.state === 'always'),
  ).length;

  return (
    <StageMenu stages={stages} actions={[{ label: t('dmz.open'), onSelect: onOpen }]}>
      {/* pointer-events-auto: xyflow turns them off on a node that cannot be
          dragged or selected */}
      <div
        role="button"
        tabIndex={0}
        className="pointer-events-auto size-full cursor-pointer rounded-lg outline-none focus-visible:ring-2 focus-visible:ring-ring"
        title={t('dmz.open')}
        onClick={onOpen}
        onKeyDown={(e) => {
          if (e.key !== 'Enter' && e.key !== ' ') return;
          e.preventDefault();
          onOpen();
        }}
      >
        <FlowCard className="gap-2 transition-colors hover:border-primary/50">
          <HiddenHandles handles={HANDLES} />
          <div className="flex items-center gap-2">
            <span className="text-sm font-medium">{t('dmz.title')}</span>
            <span className="text-xs text-muted-foreground tabular-nums">
              {t('dmz.on', { on, total: stages.length })}
            </span>
            <ChevronsLeftRight className="ml-auto size-4 text-muted-foreground" aria-hidden />
          </div>
          <ul className="grid grid-cols-2 gap-x-4 gap-y-1.5">
            {stages.map((stage) => {
              const Icon = STAGE_ICONS[stage.id];
              return (
                <li key={stage.id} className="flex min-w-0 items-center gap-1.5 text-xs">
                  <Icon className="size-3.5 shrink-0 text-muted-foreground" aria-hidden />
                  <span className="truncate">{t(`stages.${stage.id}.name`)}</span>
                  <StateBadge
                    state={stage.bypassed ? 'bypassed' : stage.state}
                    className="ml-auto"
                  />
                </li>
              );
            })}
          </ul>
        </FlowCard>
      </div>
    </StageMenu>
  );
}
